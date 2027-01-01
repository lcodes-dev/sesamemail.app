package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// Reports the app's pages show, each one query, kept next to the models whose tables they read.

// DroppedEvents counts the SNS messages ingest threw away for one reason.
type DroppedEvents struct {
	Reason string `json:"reason"`
	Count  int64  `json:"count"`
}

func DropsInTheLastWeek(ctx context.Context) ([]DroppedEvents, error) {
	return db.Table("ingest_drops").
		Select("reason").
		SelectRaw("sum(count)::bigint as count").
		Where("day", ">=", date.Today(ctx).AddDays(-7)).
		GroupBy("reason").
		Get[DroppedEvents](ctx)
}

// SentEmail is an email the workspace sent an address, with the events SES reported for it.
type SentEmail struct {
	SesMessageID string            `json:"ses_message_id"`
	Subject      *string           `json:"subject"`
	SentAt       time.Time         `json:"sent_at"`
	Events       db.JSON[[]string] `json:"events"`
}

// SentTo is the last five emails the workspace sent the address, with what happened to each.
func SentTo(ctx context.Context, workspaceID uuid.UUID, email string) ([]SentEmail, error) {
	return db.Select[SentEmail](ctx, `
		select email_events.ses_message_id,
			coalesce(max(campaigns.name), max(email_events.client_ref)) as subject,
			min(email_events.occurred_at) as sent_at,
			jsonb_agg(distinct email_events.event_type) as events
		from email_events
		left join campaigns on campaigns.id = email_events.campaign_id
		where email_events.workspace_id = ? and email_events.recipient = ?
		group by email_events.ses_message_id
		order by sent_at desc
		limit 5`,
		workspaceID, email)
}

// EventTypeCountsOf counts the workspace's events by type, among those the filter keeps whatever their type.
func EventTypeCountsOf(ctx context.Context, workspace *Workspace, filter EventFilter) ([]EventCount, error) {
	filter.EventType = ""

	return model.Related[EmailEvent](workspace, "email_events").
		Scope(filter.Apply).
		Select("event_type").
		SelectRaw("count(*) as count").
		GroupBy("event_type").
		OrderByRaw("count desc").
		Get[EventCount](ctx)
}

// SentPerIdentityIn30Days counts what each of the workspace's identities sent in the last 30 days.
func SentPerIdentityIn30Days(ctx context.Context, workspaceID uuid.UUID) (map[uuid.UUID]int64, error) {
	type sentCount struct {
		IdentityID uuid.UUID
		Sent       int64
	}
	counts, err := db.Select[sentCount](ctx, `
		select coalesce(messages.identity_id, campaigns.identity_id) as identity_id, count(*) as sent
		from email_events
		left join messages on messages.id = email_events.message_id
		left join campaigns on campaigns.id = email_events.campaign_id
		where email_events.workspace_id = ? and email_events.event_type = ? and email_events.occurred_at > ?
		  and coalesce(messages.identity_id, campaigns.identity_id) is not null
		group by 1`,
		workspaceID, SendEvent, date.Now(ctx).Add(-30*24*time.Hour))
	sent := make(map[uuid.UUID]int64, len(counts))
	for _, count := range counts {
		sent[count.IdentityID] = count.Sent
	}

	return sent, err
}

// TemplateListItem is a template as the template list shows it, with its draft and approved version numbers.
type TemplateListItem struct {
	ID             uuid.UUID    `json:"id"`
	Name           string       `json:"name"`
	Slug           string       `json:"slug"`
	Kind           TemplateKind `json:"kind"`
	DraftNumber    *int         `json:"draft_number"`
	ApprovedNumber *int         `json:"approved_number"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

func TemplateListOf(ctx context.Context, workspaceID uuid.UUID) ([]TemplateListItem, error) {
	return db.Table("templates").
		LeftJoin("template_versions as draft", "draft.id", "=", "templates.draft_version_id").
		LeftJoin("template_versions as approved", "approved.id", "=", "templates.approved_version_id").
		Select("templates.id", "templates.name", "templates.slug", "templates.kind", "templates.updated_at",
			"draft.number as draft_number", "approved.number as approved_number").
		WhereEq("templates.workspace_id", workspaceID).
		OrderBy("templates.name").
		Get[TemplateListItem](ctx)
}

// ConversationCounts are how many conversations each inbox view holds, for the inbox's chips and footer.
type ConversationCounts struct {
	Unread  int64 `json:"unread"`
	All     int64 `json:"all"`
	Open    int64 `json:"open"`
	Waiting int64 `json:"waiting"`
	Spam    int64 `json:"spam"`
	Drafts  int64 `json:"drafts"`
}

// ConversationCountsOf counts the workspace's conversations, or one inbox's when inbox is set.
func ConversationCountsOf(ctx context.Context, workspaceID uuid.UUID, inbox *uuid.UUID) (ConversationCounts, error) {
	return db.SelectOne[ConversationCounts](ctx, `
		select
			count(*) filter (where unread and status <> ?) as unread,
			count(*) filter (where status in (?, ?)) as "all",
			count(*) filter (where status = ?) as open,
			count(*) filter (where status = ?) as waiting,
			count(*) filter (where status = ?) as spam,
			count(*) filter (where status <> ? and exists (
				select 1 from conversation_drafts where conversation_drafts.conversation_id = conversations.id
			)) as drafts
		from conversations where workspace_id = ? and (?::uuid is null or inbox_id = ?)`,
		ConversationSpam, ConversationOpen, ConversationWaiting, ConversationOpen, ConversationWaiting, ConversationSpam,
		ConversationSpam, workspaceID, inbox, inbox)
}

// unreadPerInbox counts each inbox's unread conversations, spam aside.
func unreadPerInbox(ctx context.Context, workspaceID uuid.UUID) (map[uuid.UUID]int64, error) {
	type unreadCount struct {
		InboxID uuid.UUID
		Unread  int64
	}
	counts, err := db.Table("conversations").
		Select("inbox_id").
		SelectRaw("count(*) as unread").
		WhereEq("workspace_id", workspaceID).
		WhereEq("unread", true).
		WhereNe("status", ConversationSpam).
		GroupBy("inbox_id").
		Get[unreadCount](ctx)
	unread := make(map[uuid.UUID]int64, len(counts))
	for _, count := range counts {
		unread[count.InboxID] = count.Unread
	}

	return unread, err
}

// SuppressionListItem is a suppressed address with the email that caused it and who added it.
type SuppressionListItem struct {
	ID          uuid.UUID         `json:"id"`
	Email       string            `json:"email"`
	Reason      SuppressionReason `json:"reason"`
	Source      *string           `json:"source"`
	Detail      *string           `json:"detail"`
	SourceEmail *string           `json:"source_email"`
	AddedBy     *string           `json:"added_by"`
	Note        *string           `json:"note"`
	CreatedAt   time.Time         `json:"created_at"`
}

// SuppressionList is the workspace's suppressions, newest first, for the suppressions page to page through.
func SuppressionList(workspaceID uuid.UUID) *db.Query {
	return db.Table("suppressions").
		LeftJoin("email_events", "email_events.id", "=", "suppressions.email_event_id").
		LeftJoin("campaigns", "campaigns.id", "=", "email_events.campaign_id").
		LeftJoin("messages", "messages.id", "=", "email_events.message_id").
		LeftJoin("users", "users.id", "=", "suppressions.created_by").
		Select("suppressions.id", "suppressions.email", "suppressions.reason", "suppressions.source", "suppressions.detail",
			"suppressions.note", "suppressions.created_at", "users.name as added_by").
		SelectRaw("coalesce(campaigns.name, messages.client_ref) as source_email").
		WhereEq("suppressions.workspace_id", workspaceID).
		OrderByDesc("suppressions.created_at").
		OrderByDesc("suppressions.id")
}

// SuppressionCounts are how many addresses a workspace suppresses in total and by reason.
type SuppressionCounts struct {
	Total     int64 `json:"total"`
	Bounce    int64 `json:"bounce"`
	Complaint int64 `json:"complaint"`
	Manual    int64 `json:"manual"`
}

// SuppressionCountsOf counts the workspace's suppressed addresses by reason.
func SuppressionCountsOf(ctx context.Context, workspaceID uuid.UUID) (SuppressionCounts, error) {
	return db.SelectOne[SuppressionCounts](ctx, `
		select count(*) as total,
		       count(*) filter (where reason = ?) as bounce,
		       count(*) filter (where reason = ?) as complaint,
		       count(*) filter (where reason = ?) as manual
		from suppressions where workspace_id = ?`,
		Bounced, Complained, Manual, workspaceID)
}

// MemberCounts are how many of a list's members are subscribed, pending and unsubscribed.
type MemberCounts struct {
	ListID       uuid.UUID `json:"list_id"`
	Subscribed   int64     `json:"subscribed"`
	Pending      int64     `json:"pending"`
	Unsubscribed int64     `json:"unsubscribed"`
}

// MemberCountsOf counts the members of each of the workspace's lists, or only of the lists given.
func MemberCountsOf(ctx context.Context, workspaceID uuid.UUID, lists ...uuid.UUID) ([]MemberCounts, error) {
	return db.Table("list_members").
		Join("contact_lists", "contact_lists.id", "=", "list_members.list_id").
		Select("list_id").
		SelectRaw(`count(*) filter (where list_members.status = ?) as subscribed,
			count(*) filter (where list_members.status = ?) as pending,
			count(*) filter (where list_members.status = ?) as unsubscribed`,
			MemberSubscribed, MemberPending, MemberUnsubscribed).
		WhereEq("contact_lists.workspace_id", workspaceID).
		When(len(lists) > 0, func(q *db.Query) *db.Query { return q.WhereIn("list_id", lists) }).
		GroupBy("list_id").
		Get[MemberCounts](ctx)
}
