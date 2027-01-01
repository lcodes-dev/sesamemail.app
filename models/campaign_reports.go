package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/pagination"
	"uuid"
)

// The campaign pages' summaries, each one query.

// CampaignListItem is a campaign as the campaign list shows it, with its list and email.
type CampaignListItem struct {
	ID     uuid.UUID      `json:"id"`
	Name   string         `json:"name"`
	Status CampaignStatus `json:"status"`
	Total  int            `json:"total"`
	Sent   int            `json:"sent"`
	Failed int            `json:"failed"`
	// List, Template and Number are nil for a campaign another app relays.
	List        *string    `json:"list"`
	Template    *string    `json:"template"`
	Number      *int       `json:"number"`
	ScheduledAt *time.Time `json:"scheduled_at"`
}

func CampaignListOf(ctx context.Context, workspaceID uuid.UUID) ([]CampaignListItem, error) {
	return db.Table("campaigns").
		LeftJoin("contact_lists", "contact_lists.id", "=", "campaigns.list_id").
		LeftJoin("template_versions", "template_versions.id", "=", "campaigns.template_version_id").
		LeftJoin("templates", "templates.id", "=", "template_versions.template_id").
		Select("campaigns.id", "campaigns.name", "campaigns.status", "campaigns.total", "campaigns.sent", "campaigns.failed",
			"campaigns.scheduled_at", "contact_lists.name as list", "templates.name as template", "template_versions.number").
		WhereEq("campaigns.workspace_id", workspaceID).
		OrderByDesc("campaigns.created_at").
		Get[CampaignListItem](ctx)
}

// Audience is a list with how many people a campaign to it reaches: confirmed subscribers who can still receive
// mail.
type Audience struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	FromAddress    *string   `json:"from_address"`
	Subscribed     int64     `json:"subscribed"`
	ArchiveEnabled bool      `json:"archive_enabled"`
}

func AudiencesOf(ctx context.Context, workspaceID uuid.UUID) ([]Audience, error) {
	return db.Select[Audience](ctx, `
		select contact_lists.id, contact_lists.name, contact_lists.from_address, contact_lists.archive_enabled,
		       (select count(*) from list_members join contacts on contacts.id = list_members.contact_id
		        where list_members.list_id = contact_lists.id and list_members.status = ? and contacts.status = ?
		          and not exists (select 1 from suppressions
		                          where suppressions.workspace_id = contact_lists.workspace_id
		                            and suppressions.email = contacts.email)) as subscribed
		from contact_lists
		where contact_lists.workspace_id = ?
		order by contact_lists.name`, MemberSubscribed, ContactActive, workspaceID)
}

// ApprovedEmail is an approved version of a marketing template, as the new campaign sheet offers it.
type ApprovedEmail struct {
	VersionID  uuid.UUID  `json:"version_id"`
	TemplateID uuid.UUID  `json:"template_id"`
	Template   string     `json:"template"`
	Number     int        `json:"number"`
	Subject    string     `json:"subject"`
	ApprovedAt *time.Time `json:"approved_at"`
}

func ApprovedEmailsOf(ctx context.Context, workspaceID uuid.UUID, kind TemplateKind) ([]ApprovedEmail, error) {
	return db.Select[ApprovedEmail](ctx, `
		select template_versions.id as version_id, templates.id as template_id, templates.name as template,
		       template_versions.number, template_versions.subject,
		       (select max(created_at) from template_approvals
		        where template_version_id = template_versions.id) as approved_at
		from templates join template_versions on template_versions.id = templates.approved_version_id
		where templates.workspace_id = ? and templates.kind = ?
		order by templates.name`, workspaceID, kind)
}

// EmailVersionsOf are the versions by their ids, approved or since replaced, as ApprovedEmailsOf lists them.
func EmailVersionsOf(ctx context.Context, workspaceID uuid.UUID, versionIDs []uuid.UUID) ([]ApprovedEmail, error) {
	return db.Select[ApprovedEmail](ctx, `
		select template_versions.id as version_id, templates.id as template_id, templates.name as template,
		       template_versions.number, template_versions.subject
		from template_versions join templates on templates.id = template_versions.template_id
		where templates.workspace_id = ? and template_versions.id in (?)`, workspaceID, db.In(versionIDs))
}

// WaitingByProvider counts who still gets a started campaign at each provider.
func WaitingByProvider(ctx context.Context, campaignID uuid.UUID) (map[Provider]int, error) {
	rows, err := db.Table("campaign_recipients").Select("provider").SelectRaw("count(*) as waiting").
		WhereEq("campaign_id", campaignID).WhereEq("status", RecipientQueued).GroupBy("provider").
		Get[struct {
		Provider Provider
		Waiting  int
	}](ctx)
	people := make(map[Provider]int, len(rows))
	for _, row := range rows {
		people[row.Provider] = row.Waiting
	}

	return people, err
}

// PublishedIssue is a campaign people can read in its list's archive.
type PublishedIssue struct {
	ID        uuid.UUID `json:"id"`
	Subject   string    `json:"subject"`
	StartedAt time.Time `json:"started_at"`
}

// PublishedIssuesOf are the list's latest issues, under the subject that won when it tested several.
func PublishedIssuesOf(ctx context.Context, listID uuid.UUID, most int) ([]PublishedIssue, error) {
	return db.Select[PublishedIssue](ctx, `
		select campaigns.id, coalesce(campaign_variants.subject, campaigns.subject_override, template_versions.subject) as subject, campaigns.started_at
		from campaigns join template_versions on template_versions.id = campaigns.template_version_id
		left join campaign_variants on campaign_variants.id = campaigns.winner_variant_id
		where campaigns.list_id = ? and campaigns.published_at is not null and campaigns.started_at is not null
		order by campaigns.started_at desc limit ?`, listID, most)
}

// RecipientLedgerRow is one person on a campaign's recipient ledger, with what became of their email.
type RecipientLedgerRow struct {
	ID           uuid.UUID       `json:"id"`
	ContactID    *uuid.UUID      `json:"contact_id"`
	Email        string          `json:"email"`
	Name         *string         `json:"name"`
	Status       RecipientStatus `json:"status"`
	Engagement   string          `json:"engagement"`
	VariantLabel string          `json:"variant_label"`
	LastError    *string         `json:"last_error"`
	SentAt       *time.Time      `json:"sent_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// RecipientSummary counts the campaign's recipients by what became of them, for the ledger's tabs.
type RecipientSummary struct {
	All     int64 `json:"all"`
	Opened  int64 `json:"opened"`
	Clicked int64 `json:"clicked"`
	Bounced int64 `json:"bounced"`
	Failed  int64 `json:"failed"`
	Skipped int64 `json:"skipped"`
	Queued  int64 `json:"queued"`
}

const (
	recipientOpened     = `exists (select 1 from email_events where email_events.message_id = campaign_recipients.message_id and email_events.event_type = 'open' and not email_events.machine)`
	recipientClicked    = `exists (select 1 from email_events where email_events.message_id = campaign_recipients.message_id and email_events.event_type = 'click' and not email_events.machine)`
	recipientBounced    = `exists (select 1 from email_events where email_events.message_id = campaign_recipients.message_id and email_events.event_type = 'bounce')`
	recipientComplained = `exists (select 1 from email_events where email_events.message_id = campaign_recipients.message_id and email_events.event_type = 'complaint')`
	recipientDelivered  = `exists (select 1 from email_events where email_events.message_id = campaign_recipients.message_id and email_events.event_type = 'delivery')`
)

const recipientPageSize = 50

// CampaignRecipientSummary counts everyone on the campaign by tab in one query.
func CampaignRecipientSummary(ctx context.Context, campaignID uuid.UUID) (RecipientSummary, error) {
	return db.SelectOne[RecipientSummary](ctx, `
		select count(*) as "all",
		       count(*) filter (where `+recipientOpened+`) as opened,
		       count(*) filter (where `+recipientClicked+`) as clicked,
		       count(*) filter (where `+recipientBounced+`) as bounced,
		       count(*) filter (where status = ?) as failed,
		       count(*) filter (where status = ?) as skipped,
		       count(*) filter (where status = ?) as queued
		from campaign_recipients
		where campaign_id = ?`,
		RecipientFailed, RecipientSkipped, RecipientQueued, campaignID)
}

// CampaignRecipientsPage lists the campaign's recipients a page at a time, filtered by status tab and searched by
// email or contact name.
func CampaignRecipientsPage(ctx context.Context, campaignID uuid.UUID, status, search string, page pagination.Page) (*pagination.Paginator[RecipientLedgerRow], error) {
	page.Size = recipientPageSize
	query := db.Table("campaign_recipients").
		LeftJoin("contacts", "contacts.id", "=", "campaign_recipients.contact_id").
		LeftJoin("campaign_variants", "campaign_variants.id", "=", "campaign_recipients.variant_id").
		Select("campaign_recipients.id", "campaign_recipients.contact_id", "campaign_recipients.email", "contacts.name",
			"campaign_recipients.status", "campaign_recipients.last_error", "campaign_recipients.sent_at",
			"campaign_recipients.updated_at").
		SelectRaw(`case when campaign_variants.id is not null then chr(65 + campaign_variants.position) else '' end as variant_label`).
		SelectRaw(`case
			when `+recipientClicked+` then 'clicked'
			when `+recipientOpened+` then 'opened'
			when `+recipientBounced+` then 'bounced'
			when `+recipientComplained+` then 'complained'
			when `+recipientDelivered+` then 'delivered'
			else ''
		end as engagement`).
		WhereEq("campaign_recipients.campaign_id", campaignID)
	switch status {
	case "opened":
		query = query.WhereRaw(recipientOpened)
	case "clicked":
		query = query.WhereRaw(recipientClicked)
	case "bounced":
		query = query.WhereRaw(recipientBounced)
	case "failed":
		query = query.WhereEq("campaign_recipients.status", RecipientFailed)
	case "skipped":
		query = query.WhereEq("campaign_recipients.status", RecipientSkipped)
	case "queued":
		query = query.WhereEq("campaign_recipients.status", RecipientQueued)
	}
	if text := strings.TrimSpace(search); text != "" {
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("strpos(lower(campaign_recipients.email), lower(?)) > 0", text).
				OrWhereRaw("strpos(lower(coalesce(contacts.name, '')), lower(?)) > 0", text)
		})
	}

	return query.OrderByDesc("campaign_recipients.updated_at").OrderBy("campaign_recipients.id").
		Paginate[RecipientLedgerRow](ctx, page)
}
