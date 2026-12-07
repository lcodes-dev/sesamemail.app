package dashboard

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/models"
)

// metric is one count over the last 24 hours: its total, the total the day before, and an hourly series, oldest first.
type metric struct {
	Total  int64   `json:"total"`
	Before int64   `json:"before"`
	Hourly []int64 `json:"hourly"`
}

type stats struct {
	Sent       metric `json:"sent"`
	Delivered  metric `json:"delivered"`
	Bounced    metric `json:"bounced"`
	Complained metric `json:"complained"`
}

type hourCount struct {
	EventType models.EventType
	HoursAgo  int
	Count     int64
}

type latestEvent struct {
	ID         uuid.UUID        `json:"id"`
	EventType  models.EventType `json:"event_type"`
	Recipient  string           `json:"recipient"`
	Email      *string          `json:"email"`
	OccurredAt time.Time        `json:"occurred_at"`
}

// aiDraft is a template whose newest draft came from an AI app and waits for a person.
type aiDraft struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	App    *string   `json:"app"`
	Issues int       `json:"issues"`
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

// sendingNow is a campaign under way, for "Sending now", with how its delivered mail is doing.
type sendingNow struct {
	ID           uuid.UUID             `json:"id"`
	Name         string                `json:"name"`
	ListName     string                `json:"list_name"`
	Status       models.CampaignStatus `json:"status"`
	Total        int                   `json:"total"`
	Sent         int                   `json:"sent"`
	Failed       int                   `json:"failed"`
	Rate         float64               `json:"rate"`
	Remaining    int64                 `json:"remaining"`
	Delivered    int64                 `json:"delivered"`
	Opened       int64                 `json:"opened"`
	Clicked      int64                 `json:"clicked"`
	Unsubscribed int64                 `json:"unsubscribed"`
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
	stats, err := statsOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	endpoints, err := models.HealthOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	failing := slices.DeleteFunc(endpoints, func(e models.EndpointHealth) bool { return !e.Failing() })
	sending, err := sendingNowIn(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	latestEvents, err := db.Select[latestEvent](r, `
		select email_events.id, email_events.event_type, email_events.recipient, email_events.occurred_at,
		       coalesce(campaigns.name, messages.client_ref) as email
		from email_events
		left join campaigns on campaigns.id = email_events.campaign_id
		left join messages on messages.id = email_events.message_id
		where email_events.workspace_id = ?
		order by email_events.occurred_at desc
		limit 4`, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	aiDrafts, err := db.Select[aiDraft](r, `
		select templates.id, templates.name, coalesce(oauth_clients.name, personal_access_tokens.name) as app,
		       jsonb_array_length(draft.lint::jsonb) as issues
		from templates
		join template_versions draft on draft.id = templates.draft_version_id
		left join personal_access_tokens on personal_access_tokens.id = draft.created_by_token
		left join oauth_clients on oauth_clients.id = personal_access_tokens.oauth_client_id
		where templates.workspace_id = ? and draft.source = ?
		  and templates.approved_version_id is distinct from templates.draft_version_id
		order by draft.created_at desc`, workspace.ID, models.SourceMCP)
	if err != nil {
		return web.Fail(err)
	}
	hasEvents, err := model.Related[models.EmailEvent](&workspace, "email_events").Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	hasTemplates, err := model.Related[models.Template](&workspace, "templates").Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	hasKeys, err := model.Related[models.ApiKey](&workspace, "api_keys").WhereNull("revoked_at").Exists(r)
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
		"ai_drafts":        aiDrafts,
		"first_run":        !hasEvents,
		"has_templates":    hasTemplates,
		"has_keys":         hasKeys,
	})
}

func statsOf(ctx context.Context, workspaceID uuid.UUID) (stats, error) {
	now := date.Now(ctx)
	counts, err := db.Select[hourCount](ctx, `
		select event_type, floor(extract(epoch from (?::timestamptz - occurred_at)) / 3600)::int as hours_ago,
		       count(*) as count
		from email_events
		where workspace_id = ? and occurred_at > ?
		  and event_type in ('send', 'delivery', 'bounce', 'complaint')
		group by 1, 2`,
		now, workspaceID, now.Add(-48*time.Hour))
	s := stats{}
	metrics := map[models.EventType]*metric{
		models.SendEvent:      &s.Sent,
		models.DeliveryEvent:  &s.Delivered,
		models.BounceEvent:    &s.Bounced,
		models.ComplaintEvent: &s.Complained,
	}
	for _, m := range metrics {
		m.Hourly = make([]int64, 24)
	}
	for _, c := range counts {
		m := metrics[c.EventType]
		if c.HoursAgo >= 0 && c.HoursAgo < 24 {
			m.Total += c.Count
			m.Hourly[23-c.HoursAgo] += c.Count
		} else {
			m.Before += c.Count
		}
	}

	return s, err
}

func sendingNowIn(ctx context.Context, workspaceID uuid.UUID) ([]sendingNow, error) {
	return db.Select[sendingNow](ctx, `
		select campaigns.id, campaigns.name, contact_lists.name as list_name, campaigns.status, campaigns.total,
		       campaigns.sent, campaigns.failed, campaigns.rate,
		       (select count(*) from campaign_recipients
		        where campaign_id = campaigns.id and status in (?, ?)) as remaining,
		       engagement.delivered, engagement.opened, engagement.clicked, engagement.unsubscribed
		from campaigns
		join contact_lists on contact_lists.id = campaigns.list_id
		cross join lateral (
			select count(distinct campaign_recipient_id) filter (where event_type = 'delivery') as delivered,
			       count(distinct campaign_recipient_id) filter (where event_type = 'open') as opened,
			       count(distinct campaign_recipient_id) filter (where event_type = 'click') as clicked,
			       count(distinct campaign_recipient_id) filter (where event_type = 'subscription') as unsubscribed
			from email_events where campaign_id = campaigns.id
		) engagement
		where campaigns.workspace_id = ? and campaigns.status in (?, ?) and campaigns.started_at is not null
		order by campaigns.started_at`,
		models.RecipientQueued, models.RecipientSending, workspaceID, models.CampaignSending, models.CampaignPaused)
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
