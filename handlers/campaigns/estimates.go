package campaigns

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/campaigns"
	"app/models"
	"app/segments"
)

// Estimates say when a campaign would reach everyone, while it's being set up.
type Estimates struct{}

type Plan struct {
	FromAddress string                  `json:"from_address" transform:"lowercase"`
	People      map[models.Provider]int `json:"people"`
	StartsAt    *time.Time              `json:"starts_at"`
	Pace        *actions.ChosenPace     `json:"pace"`
}

func (f *Plan) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.FromAddress, rule.Required), rule.Field(&f.Pace))
}

type planned struct {
	campaigns.Estimate
	// Pace is the sender's own, or nil when this is its first campaign.
	Pace   *models.PaceName `json:"pace"`
	Custom *models.Pace     `json:"custom"`
	// Others is how many other campaigns wait to go out from the sender.
	Others int `json:"others"`
}

func (Estimates) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[Plan]()
	if err != nil {
		return web.Fail(err)
	}
	sender, err := model.Related[models.Identity](&workspace, "identities").Scope(models.SendsAs(form.FromAddress)).First(r)
	if db.IsNotFound(err) {
		return web.Invalid("from_address", "Pick a verified sender.")
	} else if err != nil {
		return web.Fail(err)
	}
	pace, err := models.PaceOf(r, sender.Pace, sender.CustomPace)
	if err == nil && form.Pace != nil {
		pace, err = chosen(r, form.Pace)
	}
	if err != nil {
		return web.Fail(err)
	}
	rate, err := sendRate(r, &workspace, sender.Region)
	if err != nil {
		return web.Fail(err)
	}
	start := date.Now(r)
	if form.StartsAt != nil && form.StartsAt.After(start) {
		start = *form.StartsAt
	}
	answer := planned{Pace: sender.Pace}
	if sender.CustomPace != nil {
		answer.Custom = &sender.CustomPace.V
	}
	if answer.Estimate, err = campaigns.EstimateDelivery(r, &sender, pace, form.People, start, orOne(rate)); err != nil {
		return web.Fail(err)
	}
	if answer.Others, err = models.CampaignsWaitingToSendFrom(sender.ID).Reorder().Count(r); err != nil {
		return web.Fail(err)
	}

	return web.JSON(answer)
}

func chosen(ctx context.Context, pace *actions.ChosenPace) (models.Pace, error) {
	if pace.Custom != nil {
		return models.PaceOf(ctx, &pace.Name, new(db.NewJSON(*pace.Custom)))
	}

	return models.PaceOf(ctx, &pace.Name, nil)
}

func orOne(rate *float64) float64 {
	if rate == nil {
		return 1
	}

	return *rate
}

// delivery is how a waiting or sending campaign gets on with each provider.
type delivery struct {
	campaigns.Estimate
	Sender     string             `json:"sender"`
	SenderPace *models.PaceName   `json:"sender_pace"`
	Custom     *models.Pace       `json:"custom"`
	Others     int                `json:"others"`
	Providers  []providerProgress `json:"providers"`
}

type providerProgress struct {
	Provider models.Provider `json:"provider"`
	Waiting  int             `json:"waiting"`
	// Today and Limit are what the sender sent the provider today, for all of its campaigns, and the most it may.
	Today  int                   `json:"today"`
	Limit  int                   `json:"limit"`
	Paused *string               `json:"paused"`
	Stage  *models.RecoveryStage `json:"stage"`
}

func deliveryOf(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign, rate *float64) (*delivery, error) {
	switch campaign.Status {
	case models.CampaignCompleted, models.CampaignCancelled:
		return nil, nil
	}
	if campaign.IdentityID == nil {
		return nil, nil
	}
	sender, err := model.Find[models.Identity](ctx, *campaign.IdentityID)
	if err != nil {
		return nil, err
	}
	people, err := waitingAt(ctx, workspace, campaign)
	if err != nil {
		return nil, err
	}
	pace, err := models.PaceOf(ctx, sender.Pace, sender.CustomPace)
	if err == nil && campaign.Pace != nil {
		pace, err = models.PaceOf(ctx, campaign.Pace, nil)
	}
	if err != nil {
		return nil, err
	}
	start := date.Now(ctx)
	if campaign.ScheduledAt != nil && campaign.ScheduledAt.After(start) {
		start = *campaign.ScheduledAt
	}
	progress := &delivery{Sender: sender.Name, SenderPace: sender.Pace, Providers: []providerProgress{}}
	if sender.CustomPace != nil {
		progress.Custom = &sender.CustomPace.V
	}
	if progress.Estimate, err = campaigns.EstimateDelivery(ctx, &sender, pace, people, start, min(orOne(rate), campaign.Rate)); err != nil {
		return nil, err
	}
	if progress.Others, err = models.CampaignsWaitingToSendFrom(sender.ID).WhereNe("id", campaign.ID).Reorder().Count(ctx); err != nil {
		return nil, err
	}
	pauses, err := db.Table("provider_pauses").WhereEq("campaign_id", campaign.ID).WhereNull("resumed_at").Get[models.ProviderPause](ctx)
	if err != nil {
		return nil, err
	}
	reasons := map[models.Provider]string{}
	for _, pause := range pauses {
		reasons[pause.Provider] = pause.Reason
	}
	standings, err := models.ProvidersOf(ctx, sender.ID)
	if err != nil {
		return nil, err
	}
	days, err := models.SenderDaysOf(ctx, sender.ID)
	if err != nil {
		return nil, err
	}
	for _, provider := range models.Providers {
		if people[provider] == 0 {
			continue
		}
		row := providerProgress{
			Provider: provider, Waiting: people[provider], Today: models.SentToday(days[provider], models.Today(ctx)),
			Limit: progress.Limits[provider], Stage: standings[provider].Stage,
		}
		if reason, paused := reasons[provider]; paused {
			row.Paused = &reason
		}
		progress.Providers = append(progress.Providers, row)
	}

	return progress, nil
}

// waitingAt counts who still gets the campaign at each provider: everyone it would go to before it starts.
func waitingAt(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign) (map[models.Provider]int, error) {
	if campaign.StartedAt == nil {
		filter, err := audienceOf(ctx, campaign)
		if err != nil {
			return nil, err
		}
		preview, err := segments.Count(ctx, workspace.ID, *campaign.ListID, filter)

		return preview.Providers, err
	}
	rows, err := db.Select[struct {
		Provider models.Provider
		Waiting  int
	}](ctx, `select provider, count(*) as waiting from campaign_recipients where campaign_id = ? and status = ? group by 1`,
		campaign.ID, models.RecipientQueued)
	people := map[models.Provider]int{}
	for _, row := range rows {
		people[row.Provider] = row.Waiting
	}

	return people, err
}

func audienceOf(ctx context.Context, campaign *models.Campaign) (*models.Filter, error) {
	switch {
	case campaign.AudienceFilter != nil:
		return &campaign.AudienceFilter.V, nil
	case campaign.SegmentID == nil:
		return nil, nil
	}
	segment, err := model.Find[models.Segment](ctx, *campaign.SegmentID)

	return &segment.Filter.V, err
}
