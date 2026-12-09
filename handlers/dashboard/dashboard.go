package dashboard

import (
	"cmp"
	"context"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/internal/billing"
	"app/models"
)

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
	Region  string              `json:"region"`
	Status  models.WiringStatus `json:"status"`
	Access  models.RegionStatus `json:"access"`
	Max24h  float64             `json:"max_24h"`
	MaxRate float64             `json:"max_rate"`
	Sent24h float64             `json:"sent_24h"`
	Error   *string             `json:"error"`
}

// sendingNow is a campaign under way, for "Sending now", with how its delivered mail is doing.
// inboxSummary is an inbox at a glance: what's open, who's on it, and how long the oldest customer has waited.
type inboxSummary struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Receiving     bool       `json:"receiving"`
	Open          int64      `json:"open"`
	Unassigned    int64      `json:"unassigned"`
	Urgent        int64      `json:"urgent"`
	OldestWaiting *time.Time `json:"oldest_waiting"`
}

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
	regions, err := workspace.Regions().OrderBy("region").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	identities, err := model.Related[models.Identity](&workspace, "identities").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	stats, err := models.StatsOf(r, &workspace.ID)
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
	summary, err := billing.SummaryOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canResume, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	canManageBilling, err := auth.Can(r, models.ManageBilling(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	inboxes, err := inboxesOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	var paused *string
	if workspace.SendingStatus == models.Paused {
		paused = cmp.Or(workspace.StatusNote, new(""))
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection":         connection,
		"regions":            cards(regions),
		"problems":           problems,
		"identities":         identities,
		"stats":              stats,
		"failing_webhooks":   failing,
		"sending":            sending,
		"latest_events":      latestEvents,
		"ai_drafts":          aiDrafts,
		"inboxes":            inboxes,
		"first_run":          !hasEvents,
		"has_templates":      hasTemplates,
		"has_keys":           hasKeys,
		"billing":            summary,
		"can_manage_billing": canManageBilling,
		"paused":             paused,
		"can_resume":         canResume,
	})
}

func inboxesOf(ctx context.Context, workspaceID uuid.UUID) ([]inboxSummary, error) {
	return db.Select[inboxSummary](ctx, `
		select inboxes.id, inboxes.name, inboxes.last_email_at is not null as receiving,
			count(conversations.id) filter (where conversations.status = 'open') as open,
			count(conversations.id) filter (where conversations.status = 'open' and conversations.assignee_id is null) as unassigned,
			count(conversations.id) filter (where conversations.status = 'open' and conversations.priority = 'urgent') as urgent,
			min(conversations.last_message_at) filter (where conversations.status = 'open' and not conversations.last_from_us) as oldest_waiting
		from inboxes
		left join conversations on conversations.inbox_id = inboxes.id
		where inboxes.workspace_id = ?
		group by inboxes.id
		order by inboxes.name`,
		workspaceID)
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
	failed, err := connection.Regions().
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

func cards(regions []models.ConnectionRegion) []regionCard {
	cards := make([]regionCard, len(regions))
	for i, region := range regions {
		cards[i] = regionCard{
			Region:  region.Region,
			Status:  region.WiringStatus,
			Access:  region.Status,
			Max24h:  region.Max24h,
			MaxRate: region.MaxRate,
			Sent24h: region.Sent24h,
			Error:   region.WiringError,
		}
	}

	return cards
}
