package models

import (
	"time"

	"go.laravel.com/crypt"
	"uuid"

	"app/aws"
)

type Message struct {
	ID                   uuid.UUID    `json:"id"`
	WorkspaceID          uuid.UUID    `json:"workspace_id"`
	ConnectionRegionID   uuid.UUID    `json:"connection_region_id"`
	IdentityID           *uuid.UUID   `json:"identity_id"`
	Region               string       `json:"region"`
	Source               Source       `json:"source"`
	ApiKeyID             *uuid.UUID   `json:"api_key_id"`
	IdempotencyKeyDigest *string      `json:"-"`
	RequestDigest        string       `json:"-"`
	FromAddress          string       `json:"from_address"`
	ToCount              int32        `json:"to_count"`
	CcCount              int32        `json:"cc_count"`
	BccCount             int32        `json:"bcc_count"`
	RecipientsPreview    string       `json:"recipients_preview"`
	ClientRef            *string      `json:"client_ref"`
	State                MessageState `json:"state"`
	StateReason          *string      `json:"state_reason"`
	SesMessageID         *string      `json:"ses_message_id"`
	ThrottleCount        int32        `json:"throttle_count" db:",default"`
	LastEvent            *string      `json:"last_event"`
	LastEventAt          *time.Time   `json:"last_event_at"`
	ClaimedAt            *time.Time   `json:"claimed_at"`
	DispatchedAt         *time.Time   `json:"dispatched_at"`
	SendAfter            *time.Time   `json:"send_after"`
	CampaignRecipientID  *uuid.UUID   `json:"campaign_recipient_id"`
	TerminalAt           *time.Time   `json:"terminal_at"`
	CreatedAt            time.Time    `json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`

	Workspace        *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	ConnectionRegion *ConnectionRegion `json:"connection_region,omitzero" model:"belongs_to"`
	Identity         *Identity         `json:"identity,omitzero" model:"belongs_to"`
	ApiKey           *ApiKey           `json:"api_key,omitzero" model:"belongs_to"`
	SendAttempts     []SendAttempt     `json:"send_attempts,omitzero" model:"has_many"`
}

type Source string

const (
	FromAPI    Source = "api"
	FromTest   Source = "test"
	FromSystem Source = "system"
	FromInbox  Source = "inbox"
	// FromCampaign is one recipient's email of a campaign.
	FromCampaign Source = "campaign"
)

type MessageState string

const (
	Queued    MessageState = "queued"
	Sending   MessageState = "sending"
	Accepted  MessageState = "accepted"
	Rejected  MessageState = "rejected"
	Uncertain MessageState = "uncertain"
)

func (m *Message) RecipientCount() int {
	return int(m.ToCount + m.CcCount + m.BccCount)
}

type SendAttempt struct {
	ID           uuid.UUID       `json:"id"`
	MessageID    uuid.UUID       `json:"message_id"`
	Ordinal      int32           `json:"ordinal"`
	StartedAt    time.Time       `json:"started_at"`
	FinishedAt   *time.Time      `json:"finished_at"`
	Outcome      *AttemptOutcome `json:"outcome"`
	HTTPStatus   *int32          `json:"http_status" db:"http_status"`
	AwsErrorCode *string         `json:"aws_error_code"`
	AwsRequestID *string         `json:"aws_request_id"`
	SesMessageID *string         `json:"ses_message_id"`
}

type AttemptOutcome string

const (
	AttemptAccepted  AttemptOutcome = "accepted"
	AttemptRejected  AttemptOutcome = "rejected"
	AttemptUncertain AttemptOutcome = "uncertain"
	AttemptThrottled AttemptOutcome = "throttled"
)

// TransientPayload is a message's content, kept encrypted only until SES has it.
type TransientPayload struct {
	ID        uuid.UUID                `json:"message_id" db:"message_id"`
	Content   crypt.Encrypted[Payload] `json:"-"`
	ExpiresAt time.Time                `json:"expires_at"`
}

type Payload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Cc      []string `json:"cc"`
	Bcc     []string `json:"bcc"`
	ReplyTo []string `json:"reply_to"`
	Subject string   `json:"subject"`
	HTML    *string  `json:"html"`
	Text    *string  `json:"text"`
	// Headers thread inbox replies and carry a campaign's unsubscribe links; the API doesn't set any.
	Headers [][2]string `json:"headers,omitempty"`
	// Marketing mail goes out through the marketing configuration set, which also tracks opens and clicks.
	Marketing bool `json:"marketing,omitempty"`
	// Tags are added to the ones every send carries, such as a campaign's.
	Tags [][2]string `json:"tags,omitempty"`
}

func (p Payload) Recipients() []string {
	return append(append(append([]string{}, p.To...), p.Cc...), p.Bcc...)
}

func (p Payload) Outgoing() aws.OutgoingEmail {
	return aws.OutgoingEmail{
		From:    p.From,
		To:      p.To,
		Cc:      p.Cc,
		Bcc:     p.Bcc,
		ReplyTo: p.ReplyTo,
		Subject: p.Subject,
		HTML:    p.HTML,
		Text:    p.Text,
		Headers: p.Headers,
	}
}
