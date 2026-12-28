package campaigns

import (
	"context"
	"math"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/models"
	"app/notifications"
)

const (
	// readAfter is how long people get to open a campaign before its results are compared.
	readAfter = 24 * time.Hour
	// enoughReaders and enoughCampaigns are what a verdict needs: in a simulation, fewer readers gave false alarms.
	enoughReaders   = 300
	enoughCampaigns = 3
	comparedWith    = 6
	clearDrop       = 0.7
	certain         = 1.96
)

// JudgeProviders looks, once a day, at campaigns that finished a day ago: when the regular readers at one provider
// suddenly react much less than everybody else's, that provider is probably filing the mail as spam.
func JudgeProviders(ctx context.Context) error {
	now := date.Now(ctx)
	campaigns, err := model.Query[models.Campaign]().
		WhereEq("status", models.CampaignCompleted).
		WhereNotNull("identity_id").
		WhereBetween("completed_at", now.Add(-7*24*time.Hour), now.Add(-readAfter)).
		WhereRaw("not exists (select 1 from provider_results where provider_results.campaign_id = campaigns.id)").
		OrderBy("completed_at").
		Get(ctx)
	if err != nil {
		return err
	}
	for i := range campaigns {
		if err := judge(ctx, &campaigns[i]); err != nil {
			return err
		}
	}

	return nil
}

func judge(ctx context.Context, campaign *models.Campaign) error {
	results, err := resultsOf(ctx, campaign)
	if err != nil {
		return err
	}
	for i := range results {
		result := &results[i]
		others := models.ProviderResult{}
		for _, other := range results {
			if other.Provider != result.Provider {
				others.Readers, others.Opened, others.Clicked = others.Readers+other.Readers, others.Opened+other.Opened, others.Clicked+other.Clicked
			}
		}
		result.OpenRatio = ratio(result.Opened, result.Readers, others.Opened, others.Readers)
		result.ClickRatio = ratio(result.Clicked, result.Readers, others.Clicked, others.Readers)
		history, err := db.Table("provider_results").
			WhereEq("identity_id", result.IdentityID).WhereEq("provider", result.Provider).Where("readers", ">=", enoughReaders).
			OrderByDesc("created_at").Limit(comparedWith).Get[models.ProviderResult](ctx)
		if err != nil {
			return err
		}
		result.Verdict = verdictOn(*result, others, history)
		_, err = db.Exec(ctx, `
			insert into provider_results (campaign_id, provider, identity_id, readers, opened, clicked, open_ratio, click_ratio, verdict, created_at)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) on conflict do nothing`,
			result.CampaignID, result.Provider, result.IdentityID, result.Readers, result.Opened, result.Clicked, result.OpenRatio,
			result.ClickRatio, result.Verdict, date.Now(ctx))
		if err != nil {
			return err
		}
		if err := act(ctx, campaign, *result); err != nil {
			return err
		}
	}

	return nil
}

// resultsOf counts only people who engaged within three months: they normally open, so their silence means something.
func resultsOf(ctx context.Context, campaign *models.Campaign) ([]models.ProviderResult, error) {
	reacted := `exists (select 1 from email_events where email_events.campaign_recipient_id = campaign_recipients.id
		and email_events.event_type = ? and not email_events.machine)`

	return db.Select[models.ProviderResult](ctx, `
		select campaign_id, provider, ?::uuid as identity_id, count(*) as readers,
		       count(*) filter (where `+reacted+`) as opened, count(*) filter (where `+reacted+`) as clicked
		from campaign_recipients
		where campaign_id = ? and status = ? and tier in (?, ?)
		group by campaign_id, provider`,
		campaign.IdentityID, models.OpenEvent, models.ClickEvent, campaign.ID, models.RecipientSent, models.TierA, models.TierB)
}

func ratio(part, whole, otherPart, otherWhole int) *float64 {
	if whole == 0 || otherPart == 0 {
		return nil
	}

	return new(float64(part) / float64(whole) / (float64(otherPart) / float64(otherWhole)))
}

// verdictOn compares the provider with its own past: opens alone are a clue, clicks have to agree.
func verdictOn(result, others models.ProviderResult, history []models.ProviderResult) models.ProviderHealth {
	opens, clicks := medians(history)
	if result.Readers < enoughReaders || others.Readers < enoughReaders || len(history) < enoughCampaigns || opens == 0 || result.OpenRatio == nil {
		return models.TooLittle
	}
	expected := opens * float64(others.Opened) / float64(others.Readers)
	if !dropped(*result.OpenRatio, opens, result.Opened, result.Readers, expected) {
		return models.Healthy
	}
	if clicks > 0 && result.ClickRatio != nil {
		expected := clicks * float64(others.Clicked) / float64(others.Readers)
		if dropped(*result.ClickRatio, clicks, result.Clicked, result.Readers, expected) {
			return models.LikelySpam
		}
	}

	return models.PossibleSpam
}

// dropped says whether the ratio fell by 30% or more, by more than chance would explain.
func dropped(ratio, usual float64, reacted, readers int, expected float64) bool {
	expected = min(expected, 0.99)
	spread := math.Sqrt(expected * (1 - expected) / float64(readers))

	return ratio <= usual*clearDrop && spread > 0 && (expected-float64(reacted)/float64(readers))/spread > certain
}

func medians(history []models.ProviderResult) (opens, clicks float64) {
	return median(history, func(r models.ProviderResult) *float64 { return r.OpenRatio }),
		median(history, func(r models.ProviderResult) *float64 { return r.ClickRatio })
}

func median(history []models.ProviderResult, of func(models.ProviderResult) *float64) float64 {
	values := []float64{}
	for _, result := range history {
		if value := of(result); value != nil {
			values = append(values, *value)
		}
	}
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	middle := len(values) / 2
	if len(values)%2 == 0 {
		return (values[middle-1] + values[middle]) / 2
	}

	return values[middle]
}

// act shows the verdict and tells the owners, once the operator found the detector good enough to trust.
func act(ctx context.Context, campaign *models.Campaign, result models.ProviderResult) error {
	shown, err := models.Policy[bool](ctx, models.PolicyShowSpamVerdicts)
	if err != nil || !shown || result.Verdict == models.TooLittle {
		return err
	}
	standing, err := models.StandingWith(ctx, result.IdentityID, result.Provider)
	if err != nil || standing.Health == models.Blocked || standing.Stage != nil || standing.Health == result.Verdict {
		return err
	}
	identity, err := model.Query[models.Identity]().With("workspace").WhereEq("id", result.IdentityID).First(ctx)
	if err != nil {
		return err
	}
	reason := map[models.ProviderHealth]string{
		models.PossibleSpam: "Regular readers there opened “" + campaign.Name + "” much less than usual.",
		models.LikelySpam:   "Regular readers there opened and clicked “" + campaign.Name + "” much less than usual.",
	}[result.Verdict]
	if err := changeHealth(ctx, &identity, &standing, result.Verdict, reason, nil); err != nil || result.Verdict != models.LikelySpam {
		return err
	}
	page, err := urls.Route(ctx, "deliverability.show", "workspace", identity.Workspace.Slug)
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, identity.Workspace, notifications.Notice{
		Subject: Named(result.Provider) + " is probably filing your mail as spam",
		Title:   "Your mail may be going to spam",
		Body:    []string{reason, "A recovery sends to your best readers first and wins the others back over a few days."},
		Action:  "See what to do",
		URL:     page,
	})
}
