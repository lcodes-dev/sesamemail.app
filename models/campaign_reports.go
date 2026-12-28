package models

import (
	"context"
	"time"

	"go.laravel.com/db"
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

type RecipientCount struct {
	Status RecipientStatus `json:"status"`
	Count  int64           `json:"count"`
}

func RecipientCountsOf(ctx context.Context, campaignID uuid.UUID) ([]RecipientCount, error) {
	return db.Table("campaign_recipients").
		Select("status").
		SelectRaw("count(*) as count").
		WhereEq("campaign_id", campaignID).
		GroupBy("status").
		Get[RecipientCount](ctx)
}

func EventCountsOf(ctx context.Context, campaignID uuid.UUID) ([]EventCount, error) {
	return db.Table("email_events").
		Select("event_type").
		SelectRaw("count(*) as count").
		WhereEq("campaign_id", campaignID).
		GroupBy("event_type").
		Get[EventCount](ctx)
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
