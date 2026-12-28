package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"uuid"
)

// CampaignVariant is one of the subject lines a campaign compares.
type CampaignVariant struct {
	ID         uuid.UUID `json:"id"`
	CampaignID uuid.UUID `json:"campaign_id"`
	Position   int       `json:"position"`
	Subject    string    `json:"subject"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// SubjectTest is how the subject lines are compared. Zero values let Sesame pick.
type SubjectTest struct {
	// Share is the percentage of people who get the test, all versions together.
	Share int `json:"share"`
	// Hours is how long the test waits before the winner goes out.
	Hours int `json:"hours"`
	// By is what the winner has most of.
	By TestMeasure `json:"by"`
}

type TestMeasure string

const (
	ByOpens  TestMeasure = "opens"
	ByClicks TestMeasure = "clicks"
)

// VariantResult is how one subject line does. Opens and clicks count people, and leave out the ones machines made.
type VariantResult struct {
	ID       uuid.UUID `json:"id"`
	Position int       `json:"position"`
	Subject  string    `json:"subject"`
	Sent     int       `json:"sent"`
	Waiting  int       `json:"waiting"`
	Opened   int       `json:"opened"`
	Clicked  int       `json:"clicked"`
}

func (r VariantResult) Of(measure TestMeasure) int {
	if measure == ByClicks {
		return r.Clicked
	}

	return r.Opened
}

func VariantResultsOf(ctx context.Context, campaignID uuid.UUID) ([]VariantResult, error) {
	reacted := `exists (select 1 from email_events where email_events.campaign_recipient_id = campaign_recipients.id
		and email_events.event_type = ? and not email_events.machine)`

	return db.Select[VariantResult](ctx, `
		select campaign_variants.id, campaign_variants.position, campaign_variants.subject,
		       count(*) filter (where campaign_recipients.status = ?) as sent,
		       count(*) filter (where campaign_recipients.status in (?, ?)) as waiting,
		       count(*) filter (where `+reacted+`) as opened,
		       count(*) filter (where `+reacted+`) as clicked
		from campaign_variants left join campaign_recipients on campaign_recipients.variant_id = campaign_variants.id
		where campaign_variants.campaign_id = ?
		group by campaign_variants.id
		order by campaign_variants.position`,
		RecipientSent, RecipientQueued, RecipientSending, OpenEvent, ClickEvent, campaignID)
}
