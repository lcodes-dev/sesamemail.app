package models

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"uuid"

	"app/events"
	"app/links"
)

type Campaign struct {
	ID          uuid.UUID      `json:"id"`
	WorkspaceID uuid.UUID      `json:"workspace_id"`
	Name        string         `json:"name"`
	Status      CampaignStatus `json:"status" db:",default"`
	// ListID and TemplateVersionID are set unless another app relays the campaign.
	ListID            *uuid.UUID `json:"list_id"`
	TemplateVersionID *uuid.UUID `json:"template_version_id"`
	FromAddress       string     `json:"from_address"`
	IdentityID        *uuid.UUID `json:"identity_id"`
	Region            string     `json:"region"`
	SubjectOverride   *string    `json:"subject_override"`
	// ReplyInboxID is the inbox that collects replies; without one they go to the From address.
	ReplyInboxID *uuid.UUID `json:"reply_inbox_id"`
	ScheduledAt  *time.Time `json:"scheduled_at"`
	Rate         float64    `json:"rate" db:",default"`
	Total        int        `json:"total"`
	Sent         int        `json:"sent"`
	Failed       int        `json:"failed"`
	Uncertain    int        `json:"uncertain"`
	StartedAt    *time.Time `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	FedUntil     *time.Time `json:"-"`
	PausedBy     *uuid.UUID `json:"paused_by"`
	PauseReason  *string    `json:"pause_reason"`
	// HoldReason is why a sending campaign waits without being paused, such as a used-up quota or warm-up.
	HoldReason *string `json:"hold_reason"`
	// HealthStop is "stopped" once the campaign paused itself for bounces or complaints, and "overridden" once a
	// person resumed it anyway, so it doesn't stop again for the same emails.
	HealthStop *string `json:"health_stop"`
	// SkipUnengaged leaves out contacts who got several campaigns and opened or clicked none in months.
	SkipUnengaged *bool `json:"skip_unengaged" db:",default"`
	// SegmentID is the part of the list it goes to. AudienceFilter is the segment's filter as it was at launch, or one
	// made just for this campaign.
	SegmentID      *uuid.UUID       `json:"segment_id"`
	AudienceFilter *db.JSON[Filter] `json:"audience_filter"`
	// SubjectTest is how its subject lines are compared, when it has more than one. While TestEndsAt is ahead, most of the
	// list waits for the winner.
	SubjectTest     *db.JSON[SubjectTest] `json:"subject_test"`
	TestEndsAt      *time.Time            `json:"test_ends_at"`
	WinnerVariantID *uuid.UUID            `json:"winner_variant_id"`
	// PublishedAt is when it was put in its list's public archive, where it shows once it starts.
	PublishedAt *time.Time `json:"published_at"`
	// Pace is a pace for this campaign alone, or nil for its sender's.
	Pace *PaceName `json:"pace"`
	// LinkTags are the UTM tags its links get. Campaigns from before there were any have none.
	LinkTags *db.JSON[links.Tags] `json:"link_tags"`
	// SendsBrokenLinks is set once a person chose to send it although some links don't work.
	SendsBrokenLinks bool `json:"sends_broken_links"`
	// RelayKey groups the requests an app makes for one bulk email. Only relayed campaigns have it.
	RelayKey *string `json:"-"`
	// FeedID is the RSS feed it was made from.
	FeedID    *uuid.UUID `json:"feed_id"`
	CreatedBy *uuid.UUID `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`

	Workspace      *Workspace          `json:"workspace,omitzero" model:"belongs_to"`
	Recipients     []CampaignRecipient `json:"recipients,omitzero" model:"has_many"`
	Variants       []CampaignVariant   `json:"variants,omitzero" model:"has_many"`
	PlacementTests []PlacementTest     `json:"placement_tests,omitzero" model:"has_many"`
}

func (c *Campaign) SkipsUnengaged() bool {
	return c.SkipUnengaged == nil || *c.SkipUnengaged
}

// Editable says whether its content and audience can still be changed: before it starts, or while it waits on a
// schedule. Campaigns another app relays have nothing here to edit.
func (c *Campaign) Editable() bool {
	if c.Relayed() {
		return false
	}

	return c.Status == CampaignDraft || c.Status == CampaignScheduled || (c.Status == CampaignPaused && c.StartedAt == nil)
}

type CampaignStatus string

const (
	CampaignDraft     CampaignStatus = "draft"
	CampaignScheduled CampaignStatus = "scheduled"
	CampaignSending   CampaignStatus = "sending"
	CampaignPaused    CampaignStatus = "paused"
	CampaignCompleted CampaignStatus = "completed"
	CampaignCancelled CampaignStatus = "cancelled"
)

const (
	HealthStopped        = "stopped"
	HealthStopOverridden = "overridden"
)

type CampaignRecipient struct {
	ID            uuid.UUID       `json:"id"`
	CampaignID    uuid.UUID       `json:"campaign_id"`
	WorkspaceID   uuid.UUID       `json:"workspace_id"`
	ContactID     *uuid.UUID      `json:"contact_id"`
	Email         string          `json:"email"`
	Provider      Provider        `json:"provider" db:",default"`
	Tier          Tier            `json:"tier" db:",default"`
	VariantID     *uuid.UUID      `json:"variant_id"`
	Status        RecipientStatus `json:"status"`
	Attempts      int             `json:"attempts"`
	NextAttemptAt *time.Time      `json:"next_attempt_at"`
	LastError     *string         `json:"last_error"`
	SesMessageID  *string         `json:"ses_message_id"`
	SentAt        *time.Time      `json:"sent_at"`
	MessageID     *uuid.UUID      `json:"message_id"`
	// RelayedEmailID is what a relayed campaign sends them, with their own Vars filled in, and Reference its Message-Id.
	RelayedEmailID *uuid.UUID               `json:"-"`
	Vars           *db.JSON[map[string]any] `json:"-"`
	Reference      *string                  `json:"-"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
}

type RecipientStatus string

const (
	RecipientQueued    RecipientStatus = "queued"
	RecipientSending   RecipientStatus = "sending"
	RecipientSent      RecipientStatus = "sent"
	RecipientFailed    RecipientStatus = "failed"
	RecipientUncertain RecipientStatus = "uncertain"
	RecipientSkipped   RecipientStatus = "skipped"
	RecipientCancelled RecipientStatus = "cancelled"
)

// LaunchSummary is what a launch tells the person who started it.
func (c *Campaign) LaunchSummary() string {
	if c.Status == CampaignScheduled {
		return "Scheduled."
	}

	return fmt.Sprintf("Launched to %d recipients.", c.Total)
}

// CampaignsWaitingToSendFrom are the scheduled and sending campaigns that would still send from an identity.
func CampaignsWaitingToSendFrom(identityID uuid.UUID) *model.Builder[Campaign] {
	return model.Query[Campaign]().
		WhereEq("identity_id", identityID).
		WhereIn("status", []CampaignStatus{CampaignScheduled, CampaignSending}).
		OrderBy("created_at")
}

// FinishCampaignIfDone brings the counters up to date, and completes the campaign once nobody is waiting or in flight.
func FinishCampaignIfDone(ctx context.Context, campaignID uuid.UUID) error {
	countOf := func(status RecipientStatus) db.Expr {
		return db.Raw("(select count(*) from campaign_recipients where campaign_id = campaigns.id and status = ?)", status)
	}
	_, err := model.Query[Campaign]().WhereEq("id", campaignID).Update(ctx, db.Values{
		"sent":      countOf(RecipientSent),
		"failed":    countOf(RecipientFailed),
		"uncertain": countOf(RecipientUncertain),
	})
	if err != nil {
		return err
	}
	completed, err := model.Query[Campaign]().
		WhereEq("id", campaignID).
		WhereEq("status", CampaignSending).
		DoesntHaveWhere[CampaignRecipient]("recipients", func(q *model.Builder[CampaignRecipient]) *model.Builder[CampaignRecipient] {
		return q.WhereIn("status", []RecipientStatus{RecipientQueued, RecipientSending})
	}).
		Update(ctx, db.Values{"status": CampaignCompleted, "completed_at": date.Now(ctx)})
	if err != nil || completed == 0 {
		return err
	}
	campaign, err := model.Find[Campaign](ctx, campaignID)
	if err != nil {
		return err
	}

	return campaign.Announce(ctx, events.CampaignCompleted)
}

// Announce tells whoever listens that the campaign started, paused or completed.
func (c *Campaign) Announce(ctx context.Context, kind events.Type) error {
	return event.Dispatch(ctx, events.Activity{
		WorkspaceID: c.WorkspaceID,
		Type:        kind,
		OccurredAt:  date.Now(ctx),
		Data: map[string]any{
			"campaign_id": c.ID, "name": c.Name, "status": c.Status, "list_id": c.ListID, "from": c.FromAddress,
			"total": c.Total, "sent": c.Sent, "failed": c.Failed, "reason": c.PauseReason,
		},
	})
}

// recipientStatusFor is what a campaign recipient becomes when the email to them settles.
var recipientStatusFor = map[MessageState]RecipientStatus{
	Accepted:  RecipientSent,
	Rejected:  RecipientFailed,
	Uncertain: RecipientUncertain,
}

var counterColumn = map[RecipientStatus]string{
	RecipientSent:      "sent",
	RecipientFailed:    "failed",
	RecipientUncertain: "uncertain",
}

// FinishCampaignRecipient settles the recipient a campaign email was for, once the email has.
func FinishCampaignRecipient(ctx context.Context, message *Message) error {
	status, settled := recipientStatusFor[message.State]
	if message.CampaignRecipientID == nil || !settled {
		return nil
	}
	recipient, err := model.Query[CampaignRecipient]().
		WhereEq("id", *message.CampaignRecipientID).
		LockForNoKeyUpdate().
		First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	previous := recipient.Status
	if status == RecipientSent && previous != RecipientSent && recipient.ContactID != nil {
		if err := MarkCampaignSent(ctx, recipient.WorkspaceID, *recipient.ContactID, date.Now(ctx)); err != nil {
			return err
		}
	}
	values := db.Values{"status": status, "ses_message_id": message.SesMessageID, "message_id": message.ID}
	if status == RecipientSent {
		values["sent_at"] = date.Now(ctx)
	}
	if message.StateReason != nil {
		values["last_error"] = *message.StateReason
	}
	if err := model.Update(ctx, &recipient, values); err != nil {
		return err
	}
	if previous != status {
		col := counterColumn[status]
		updates := db.Values{col: db.Raw(col + " + 1")}
		if prevCol, ok := counterColumn[previous]; ok {
			updates[prevCol] = db.Raw("greatest(" + prevCol + " - 1, 0)")
		}
		if _, err := model.Query[Campaign]().WhereEq("id", recipient.CampaignID).Update(ctx, updates); err != nil {
			return err
		}
	}

	stillPending, err := model.Query[CampaignRecipient]().
		WhereEq("campaign_id", recipient.CampaignID).
		WhereIn("status", []RecipientStatus{RecipientQueued, RecipientSending}).
		Exists(ctx)
	if err != nil || stillPending {
		return err
	}

	return FinishCampaignIfDone(ctx, recipient.CampaignID)
}

// FeedbackID is the short name a campaign or automation goes by in Google Postmaster Tools, which groups spam complaints
// by it.
func FeedbackID(id uuid.UUID) string { return id.String()[24:] }
