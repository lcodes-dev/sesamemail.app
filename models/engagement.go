package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"uuid"
)

// Engagement is what a contact did with campaign emails, kept past the events' retention. Opens that mail apps and
// security scanners make by themselves don't count.
type Engagement string

const (
	EngagedOpen  Engagement = "last_open_at"
	EngagedClick Engagement = "last_click_at"
	EngagedReply Engagement = "last_reply_at"
)

// Tier sorts contacts by how lately they engaged: A within a month, B within three, C is new or quieter than that,
// and D got several emails over months and never reacted.
type Tier string

const (
	TierA Tier = "A"
	TierB Tier = "B"
	TierC Tier = "C"
	TierD Tier = "D"
)

// MarkEngaged remembers that the contact opened, clicked or replied.
func MarkEngaged(ctx context.Context, workspaceID, contactID uuid.UUID, how Engagement, at time.Time) error {
	column := string(how)
	_, err := db.Exec(ctx, `
		insert into contact_engagement (contact_id, workspace_id, last_engaged_at, `+column+`, sends_since_engaged)
		select id, ?, ?, ?, 0 from contacts where id = ?
		on conflict (contact_id) do update set
			sends_since_engaged = case when excluded.last_engaged_at >= coalesce(contact_engagement.last_sent_at, '-infinity')
			                           then 0 else contact_engagement.sends_since_engaged end,
			last_engaged_at = greatest(contact_engagement.last_engaged_at, excluded.last_engaged_at),
			`+column+` = greatest(contact_engagement.`+column+`, excluded.`+column+`)`,
		workspaceID, at, at, contactID)

	return err
}

// MarkCampaignSent counts one more campaign email to the contact.
func MarkCampaignSent(ctx context.Context, workspaceID, contactID uuid.UUID, at time.Time) error {
	_, err := db.Exec(ctx, `
		insert into contact_engagement (contact_id, workspace_id, last_sent_at, sends_since_engaged)
		select id, ?, ?, 1 from contacts where id = ?
		on conflict (contact_id) do update set
			last_sent_at = greatest(contact_engagement.last_sent_at, excluded.last_sent_at),
			sends_since_engaged = contact_engagement.sends_since_engaged + 1`,
		workspaceID, at, contactID)

	return err
}

// TierSQL is the tier of each row of `contacts`, read from its engagement. It depends on today, so it's worked out when
// asked rather than stored.
func TierSQL(ctx context.Context) (string, []any, error) {
	days, err := Policy[int](ctx, PolicyAudienceUnengagedDays)
	if err != nil {
		return "", nil, err
	}
	minSends, err := Policy[int](ctx, PolicyAudienceUnengagedMinSends)
	if err != nil {
		return "", nil, err
	}
	now := date.Now(ctx)

	return `coalesce((select case
			when engagement.last_engaged_at >= ? then 'A'
			when engagement.last_engaged_at >= ? then 'B'
			when engagement.last_engaged_at >= ? or contacts.created_at >= ? or engagement.sends_since_engaged < ? then 'C'
			else 'D' end
		from contact_engagement engagement where engagement.contact_id = contacts.id), 'C')`,
		[]any{now.AddDate(0, 0, -30), now.AddDate(0, 0, -90), now.AddDate(0, 0, -days), now.AddDate(0, 0, -30), minSends}, nil
}
