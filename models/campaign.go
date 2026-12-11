package models

import (
	"fmt"
	"time"

	"go.laravel.com/model"
	"uuid"
)

type Campaign struct {
	ID                uuid.UUID      `json:"id"`
	WorkspaceID       uuid.UUID      `json:"workspace_id"`
	Name              string         `json:"name"`
	Status            CampaignStatus `json:"status" db:",default"`
	ListID            uuid.UUID      `json:"list_id"`
	TemplateVersionID uuid.UUID      `json:"template_version_id"`
	FromAddress       string         `json:"from_address"`
	IdentityID        *uuid.UUID     `json:"identity_id"`
	Region            string         `json:"region"`
	SubjectOverride   *string        `json:"subject_override"`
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
	PausedBy     *uuid.UUID `json:"paused_by"`
	PauseReason  *string    `json:"pause_reason"`
	CreatedBy    *uuid.UUID `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Workspace  *Workspace          `json:"workspace,omitzero" model:"belongs_to"`
	Recipients []CampaignRecipient `json:"recipients,omitzero" model:"has_many"`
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

type CampaignRecipient struct {
	ID            uuid.UUID       `json:"id"`
	CampaignID    uuid.UUID       `json:"campaign_id"`
	WorkspaceID   uuid.UUID       `json:"workspace_id"`
	ContactID     uuid.UUID       `json:"contact_id"`
	Email         string          `json:"email"`
	Status        RecipientStatus `json:"status"`
	Attempts      int             `json:"attempts"`
	NextAttemptAt *time.Time      `json:"next_attempt_at"`
	LastError     *string         `json:"last_error"`
	SesMessageID  *string         `json:"ses_message_id"`
	SentAt        *time.Time      `json:"sent_at"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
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
