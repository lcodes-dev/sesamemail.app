package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"uuid"
)

// The overview's summaries, each one query.

// LatestEvent is one of the workspace's newest delivery events, named by its campaign or the API's client ref.
type LatestEvent struct {
	ID         uuid.UUID `json:"id"`
	EventType  EventType `json:"event_type"`
	Recipient  string    `json:"recipient"`
	Email      *string   `json:"email"`
	OccurredAt time.Time `json:"occurred_at"`
}

func LatestEventsOf(ctx context.Context, workspaceID uuid.UUID, limit int) ([]LatestEvent, error) {
	return db.Select[LatestEvent](ctx, `
		select email_events.id, email_events.event_type, email_events.recipient, email_events.occurred_at,
		       coalesce(campaigns.name, messages.client_ref) as email
		from email_events
		left join campaigns on campaigns.id = email_events.campaign_id
		left join messages on messages.id = email_events.message_id
		where email_events.workspace_id = ?
		order by email_events.occurred_at desc
		limit ?`, workspaceID, limit)
}

// AIDraft is a template whose newest draft came from an AI app and waits for a person.
type AIDraft struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	App    *string   `json:"app"`
	Issues int       `json:"issues"`
}

func AIDraftsOf(ctx context.Context, workspaceID uuid.UUID) ([]AIDraft, error) {
	return db.Select[AIDraft](ctx, `
		select templates.id, templates.name, coalesce(oauth_clients.name, personal_access_tokens.name) as app,
		       jsonb_array_length(draft.lint::jsonb) as issues
		from templates
		join template_versions draft on draft.id = templates.draft_version_id
		left join personal_access_tokens on personal_access_tokens.id = draft.created_by_token
		left join oauth_clients on oauth_clients.id = personal_access_tokens.oauth_client_id
		where templates.workspace_id = ? and draft.source = ?
		  and templates.approved_version_id is distinct from templates.draft_version_id
		order by draft.created_at desc`, workspaceID, SourceMCP)
}

// InboxSummary is an inbox at a glance: what's open, who's on it, and how long the oldest customer has waited.
type InboxSummary struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Receiving     bool       `json:"receiving"`
	Open          int64      `json:"open"`
	Unassigned    int64      `json:"unassigned"`
	Urgent        int64      `json:"urgent"`
	OldestWaiting *time.Time `json:"oldest_waiting"`
}

func InboxSummariesOf(ctx context.Context, workspaceID uuid.UUID) ([]InboxSummary, error) {
	return db.Select[InboxSummary](ctx, `
		select inboxes.id, inboxes.name, inboxes.last_email_at is not null as receiving,
			count(conversations.id) filter (where conversations.status = ?) as open,
			count(conversations.id) filter (where conversations.status = ? and conversations.assignee_id is null) as unassigned,
			count(conversations.id) filter (where conversations.status = ? and conversations.priority = ?) as urgent,
			min(conversations.last_message_at) filter (where conversations.status = ? and not conversations.last_from_us) as oldest_waiting
		from inboxes
		left join conversations on conversations.inbox_id = inboxes.id
		where inboxes.workspace_id = ?
		group by inboxes.id
		order by inboxes.name`,
		ConversationOpen, ConversationOpen, ConversationOpen, Urgent, ConversationOpen, workspaceID)
}

// CampaignUnderWay is a campaign under way, for "Sending now", with how its delivered mail is doing.
type CampaignUnderWay struct {
	ID           uuid.UUID      `json:"id"`
	Name         string         `json:"name"`
	ListName     string         `json:"list_name"`
	Status       CampaignStatus `json:"status"`
	Total        int            `json:"total"`
	Sent         int            `json:"sent"`
	Failed       int            `json:"failed"`
	Rate         float64        `json:"rate"`
	Remaining    int64          `json:"remaining"`
	Delivered    int64          `json:"delivered"`
	Opened       int64          `json:"opened"`
	Clicked      int64          `json:"clicked"`
	Unsubscribed int64          `json:"unsubscribed"`
}

func CampaignsSendingNow(ctx context.Context, workspaceID uuid.UUID) ([]CampaignUnderWay, error) {
	return db.Select[CampaignUnderWay](ctx, `
		select campaigns.id, campaigns.name, coalesce(contact_lists.name, '') as list_name, campaigns.status, campaigns.total,
		       campaigns.sent, campaigns.failed, campaigns.rate,
		       (select count(*) from campaign_recipients
		        where campaign_id = campaigns.id and status in (?, ?)) as remaining,
		       engagement.delivered, engagement.opened, engagement.clicked, engagement.unsubscribed
		from campaigns
		left join contact_lists on contact_lists.id = campaigns.list_id
		cross join lateral (
			select count(distinct campaign_recipient_id) filter (where event_type = ?) as delivered,
			       count(distinct campaign_recipient_id) filter (where event_type = ?) as opened,
			       count(distinct campaign_recipient_id) filter (where event_type = ?) as clicked,
			       count(distinct campaign_recipient_id) filter (where event_type = ?) as unsubscribed
			from email_events where campaign_id = campaigns.id
		) engagement
		where campaigns.workspace_id = ? and campaigns.status in (?, ?) and campaigns.started_at is not null
		order by campaigns.started_at`,
		RecipientQueued, RecipientSending, DeliveryEvent, OpenEvent, ClickEvent, SubscriptionEvent,
		workspaceID, CampaignSending, CampaignPaused)
}
