// Package deliverability is the page about reaching the inbox: what each domain still needs, how fast it may send, and how
// providers take its mail.
package deliverability

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/aws/iam"
	"app/campaigns"
	"app/dmarc"
	"app/models"
	"app/onboarding"
	"app/postmaster"
	"app/services"
)

// Look is which part of the numbers the monitoring chart shows.
type Look struct {
	Days     int             `json:"days"`
	Provider models.Provider `json:"provider"`
}

func Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	look, err := r.Query[Look]()
	if err != nil {
		return web.Fail(err)
	}
	if !slices.Contains([]int{7, 30, 90}, look.Days) {
		look.Days = 30
	}
	if !slices.Contains(models.Providers, look.Provider) {
		look.Provider = ""
	}
	senders, err := model.Related[models.Identity](&workspace, "identities").
		WhereEq("receiving", false).WhereEq("status", models.IdentityVerified).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	paces, err := models.Policy[map[models.PaceName]models.Pace](r, models.PolicyWarmupPaces)
	if err != nil {
		return web.Fail(err)
	}
	canManageAws, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	outdated := connection != nil && connection.Lacks(iam.DedicatedIPsSince)
	var updatePermissionsURL *string
	if outdated && canManageAws {
		if updatePermissionsURL, err = onboarding.UpdatePermissionsURL(r, connection); err != nil {
			return web.Fail(err)
		}
	}
	now := date.Now(r)
	stats := models.StatsQuery{WorkspaceID: workspace.ID, From: now.AddDate(0, 0, -look.Days), To: now}

	return inertia.Render("deliverability/Show", inertia.Props{
		"look":                   look,
		"paces":                  paces,
		"can_manage_aws":         canManageAws,
		"permissions_outdated":   outdated,
		"update_permissions_url": updatePermissionsURL,
		"warmups":                inertia.Lazy(func(ctx context.Context) ([]warmup, error) { return warmupsOf(ctx, senders) }),
		"readiness": inertia.Defer(func(ctx context.Context) ([]readiness, error) {
			return readinessOf(ctx, workspace.ID, senders)
		}),
		"providers": inertia.Defer(func(ctx context.Context) ([]models.DeliveryStats, error) {
			q := stats
			q.GroupBy = models.ByProvider

			return models.DeliveryStatsOf(ctx, q)
		}, "stats"),
		"days": inertia.Defer(func(ctx context.Context) ([]models.DeliveryStats, error) {
			q := stats
			q.GroupBy, q.Provider = models.ByDay, look.Provider

			return models.DeliveryStatsOf(ctx, q)
		}, "stats"),
		"regions":            inertia.Lazy(func(ctx context.Context) ([]regionSettings, error) { return regionsOf(ctx, &workspace) }),
		"postmaster_enabled": services.From(r).Sesame.GoogleClientID != "",
		"dmarc":              inertia.Defer(func(ctx context.Context) ([]dmarc.Domain, error) { return dmarc.DomainsOf(ctx, &workspace) }, "dmarc"),
		"postmaster": inertia.Lazy(func(ctx context.Context) (*postmaster.Status, error) {
			return postmaster.StatusOf(ctx, workspace.ID)
		}),
	})
}

type warmup struct {
	ID        uuid.UUID        `json:"id"`
	Name      string           `json:"name"`
	Pace      *models.PaceName `json:"pace"`
	Custom    *models.Pace     `json:"custom"`
	Providers []standing       `json:"providers"`
	// Progress is the campaign the warm-up spreads over several days, or nil when none is.
	Progress *progress `json:"progress"`
}

type progress struct {
	CampaignID uuid.UUID  `json:"campaign_id"`
	Day        int        `json:"day"`
	Days       int        `json:"days"`
	FinishesAt *time.Time `json:"finishes_at"`
}

// progressOf is how far the first of the campaigns that takes more than a day is.
func progressOf(ctx context.Context, sender *models.Identity, sending []models.Campaign) (*progress, error) {
	for _, campaign := range sending {
		if campaign.StartedAt == nil {
			continue
		}
		pace, err := models.PaceOf(ctx, sender.Pace, sender.CustomPace)
		if err == nil && campaign.Pace != nil {
			pace, err = models.PaceOf(ctx, campaign.Pace, nil)
		}
		if err != nil {
			return nil, err
		}
		waiting, err := models.WaitingByProvider(ctx, campaign.ID)
		if err != nil {
			return nil, err
		}
		left, err := campaigns.EstimateDelivery(ctx, sender, pace, waiting, date.Now(ctx), campaign.Rate)
		if err != nil {
			return nil, err
		}
		day := date.Of(campaign.StartedAt.UTC()).DaysUntil(models.Today(ctx)) + 1
		if days := day - 1 + left.Days; days > 1 && len(left.Reached) > 0 {
			return &progress{CampaignID: campaign.ID, Day: day, Days: days, FinishesAt: left.FinishesAt}, nil
		}
	}

	return nil, nil
}

type standing struct {
	Provider models.Provider       `json:"provider"`
	Today    int                   `json:"today"`
	Limit    int                   `json:"limit"`
	Usual    int                   `json:"usual"`
	Health   models.ProviderHealth `json:"health"`
	Reason   *string               `json:"reason"`
	Since    *time.Time            `json:"since"`
	Stage    *models.RecoveryStage `json:"stage"`
	// Slowed is a provider that delays mail, which gets less of it a second until it stops.
	Slowed bool `json:"slowed"`
}

func warmupsOf(ctx context.Context, senders []models.Identity) ([]warmup, error) {
	rows, today := make([]warmup, len(senders)), models.Today(ctx)
	for i, sender := range senders {
		pace, err := models.PaceOf(ctx, sender.Pace, sender.CustomPace)
		if err != nil {
			return nil, err
		}
		days, err := models.SenderDaysOf(ctx, sender.ID)
		if err != nil {
			return nil, err
		}
		standings, err := models.ProvidersOf(ctx, sender.ID)
		if err != nil {
			return nil, err
		}
		waiting, err := models.CampaignsWaitingToSendFrom(sender.ID).Get(ctx)
		if err != nil {
			return nil, err
		}
		row := warmup{ID: sender.ID, Name: sender.Name, Pace: sender.Pace, Providers: []standing{}}
		if row.Progress, err = progressOf(ctx, &sender, waiting); err != nil {
			return nil, err
		}
		if sender.CustomPace != nil {
			row.Custom = &sender.CustomPace.V
		}
		for _, provider := range models.Providers {
			known, seen := standings[provider]
			if !seen && len(days[provider]) == 0 {
				continue
			}
			at := standing{
				Provider: provider, Today: models.SentToday(days[provider], today), Limit: known.DayCap(pace, provider, days[provider], today),
				Health: models.Healthy, Reason: known.HealthReason, Since: known.HealthSince, Stage: known.Stage, Slowed: seen && known.Rate < 1,
			}
			if seen {
				at.Health = known.Health
			}
			for _, day := range days[provider] {
				at.Usual = max(at.Usual, day.Sent)
			}
			row.Providers = append(row.Providers, at)
		}
		rows[i] = row
	}

	return rows, nil
}
