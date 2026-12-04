package dashboard

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/models"
)

// stats counts the last 24 hours of events, and the sends of the 24 hours before for the trend.
type stats struct {
	Sent       int64 `json:"sent"`
	SentBefore int64 `json:"sent_before"`
	Delivered  int64 `json:"delivered"`
	Bounced    int64 `json:"bounced"`
	Complained int64 `json:"complained"`
}

type regionCard struct {
	Region  string                       `json:"region"`
	Status  models.WorkspaceRegionStatus `json:"status"`
	Access  models.RegionStatus          `json:"access"`
	Max24h  float64                      `json:"max_24h"`
	MaxRate float64                      `json:"max_rate"`
	Sent24h float64                      `json:"sent_24h"`
	Error   *string                      `json:"error"`
}

// sendingNow is a campaign under way, for "Sending now".
type sendingNow struct {
	ID        uuid.UUID             `json:"id"`
	Name      string                `json:"name"`
	Status    models.CampaignStatus `json:"status"`
	Total     int                   `json:"total"`
	Sent      int                   `json:"sent"`
	Failed    int                   `json:"failed"`
	Rate      float64               `json:"rate"`
	Remaining int64                 `json:"remaining"`
}

type failingWebhook struct {
	URL    string `json:"url"`
	Failed int64  `json:"failed"`
}

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	problems := []string{}
	if connection != nil {
		if problems, err = wiringProblems(r, connection); err != nil {
			return web.Fail(err)
		}
	}
	regions, err := model.Related[models.WorkspaceRegion](&workspace, "regions").With("connection_region").OrderBy("region").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	identities, err := model.Related[models.Identity](&workspace, "identities").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	latestEvents, err := model.Related[models.EmailEvent](&workspace, "email_events").Latest("occurred_at").Limit(6).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	dayAgo := date.Now(r).Add(-24 * time.Hour)
	stats, err := db.SelectOne[stats](r, `
		select
			count(*) filter (where event_type = 'send' and occurred_at >= day_ago) as sent,
			count(*) filter (where event_type = 'send' and occurred_at < day_ago) as sent_before,
			count(*) filter (where event_type = 'delivery' and occurred_at >= day_ago) as delivered,
			count(*) filter (where event_type = 'bounce' and occurred_at >= day_ago) as bounced,
			count(*) filter (where event_type = 'complaint' and occurred_at >= day_ago) as complained
		from email_events, (select ?::timestamptz as day_ago) since
		where workspace_id = ? and occurred_at >= day_ago - interval '24 hours'`,
		dayAgo, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	failing, err := failingWebhooks(r, workspace.ID, dayAgo)
	if err != nil {
		return web.Fail(err)
	}
	sending, err := db.Select[sendingNow](r, `
		select campaigns.id, campaigns.name, campaigns.status, campaigns.total, campaigns.sent, campaigns.failed,
		       campaigns.rate,
		       (select count(*) from campaign_recipients
		        where campaign_id = campaigns.id and status in (?, ?)) as remaining
		from campaigns
		where workspace_id = ? and status in (?, ?) and started_at is not null
		order by started_at`,
		models.RecipientQueued, models.RecipientSending, workspace.ID, models.CampaignSending, models.CampaignPaused)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection":       connection,
		"regions":          cards(regions),
		"problems":         problems,
		"identities":       identities,
		"stats":            stats,
		"failing_webhooks": failing,
		"sending":          sending,
		"latest_events":    latestEvents,
	})
}

// failingWebhooks are the enabled endpoints with deliveries that haven't gone through since.
func failingWebhooks(ctx context.Context, workspaceID uuid.UUID, since time.Time) ([]failingWebhook, error) {
	return db.Select[failingWebhook](ctx, `
		select webhook_endpoints.url, count(*) as failed from webhook_deliveries
		join webhook_endpoints on webhook_endpoints.id = webhook_deliveries.endpoint_id
		where webhook_deliveries.workspace_id = ? and webhook_deliveries.created_at >= ?
			and webhook_deliveries.status <> ? and webhook_deliveries.attempts > 0
			and webhook_endpoints.enabled
		group by webhook_endpoints.url`,
		workspaceID, since, models.DeliveryDelivered)
}

func wiringProblems(ctx context.Context, connection *models.AwsConnection) ([]string, error) {
	failed, err := model.Related[models.ConnectionRegion](connection, "regions").
		WhereEq("wiring_status", models.WiringFailed).
		OrderBy("region").
		Get(ctx)
	problems := make([]string, len(failed))
	for i, region := range failed {
		problems[i] = region.Region + ": "
		if region.WiringError != nil {
			problems[i] += *region.WiringError
		}
	}

	return problems, err
}

func cards(regions []models.WorkspaceRegion) []regionCard {
	cards := make([]regionCard, len(regions))
	for i, region := range regions {
		account := region.ConnectionRegion
		cards[i] = regionCard{
			Region:  region.Region,
			Status:  region.Status,
			Access:  account.Status,
			Max24h:  account.Max24h,
			MaxRate: account.MaxRate,
			Sent24h: account.Sent24h,
			Error:   region.ProvisionError,
		}
		if region.DailyQuota != nil {
			cards[i].Max24h = float64(*region.DailyQuota)
		}
		if region.MaxRate != nil {
			cards[i].MaxRate = *region.MaxRate
		}
	}

	return cards
}
