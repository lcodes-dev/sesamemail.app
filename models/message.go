package models

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/aws"
	"app/email"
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
	// ContactID is who an automation wrote to.
	ContactID *uuid.UUID `json:"contact_id"`
	// Relayed is what an app that speaks Mailgun's API attached to it.
	Relayed    *db.JSON[Relayed] `json:"-"`
	TerminalAt *time.Time        `json:"terminal_at"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`

	Workspace        *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	ConnectionRegion *ConnectionRegion `json:"connection_region,omitzero" model:"belongs_to"`
	Identity         *Identity         `json:"identity,omitzero" model:"belongs_to"`
	ApiKey           *ApiKey           `json:"api_key,omitzero" model:"belongs_to"`
	SendAttempts     []SendAttempt     `json:"send_attempts,omitzero" model:"has_many"`
	EmailEvents      []EmailEvent      `json:"email_events,omitzero" model:"has_many"`
}

type Source string

const (
	FromAPI    Source = "api"
	FromTest   Source = "test"
	FromSystem Source = "system"
	FromInbox  Source = "inbox"
	// FromAutomation is one step of an automation.
	FromAutomation Source = "automation"
	// FromCampaign is one recipient's email of a campaign.
	FromCampaign Source = "campaign"
)

type MessageState string

const (
	// Scheduled messages wait for the time the sender picked, and only then take a send slot and quota.
	Scheduled MessageState = "scheduled"
	Queued    MessageState = "queued"
	Sending   MessageState = "sending"
	Accepted  MessageState = "accepted"
	Rejected  MessageState = "rejected"
	Uncertain MessageState = "uncertain"
	Cancelled MessageState = "cancelled"
)

type SendAttempt struct {
	ID           uuid.UUID       `json:"id"`
	MessageID    uuid.UUID       `json:"message_id"`
	Ordinal      int32           `json:"ordinal"`
	StartedAt    time.Time       `json:"started_at"`
	FinishedAt   *time.Time      `json:"finished_at"`
	Outcome      *AttemptOutcome `json:"outcome"`
	AwsErrorCode *string         `json:"aws_error_code"`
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
	// Untracked marketing mail goes out without counting opens and clicks.
	Untracked bool `json:"untracked,omitempty"`
	// Tags are added to the ones every send carries, such as a campaign's.
	Tags [][2]string `json:"tags,omitempty"`
	// Files are the email's attachments.
	Files []File `json:"files,omitempty"`
}

// File is a file to send: a reply's is on the storage disk, where the conversation keeps it, and one sent through
// the API comes with the email and goes with it.
type File struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Path        string `json:"path,omitempty"`
	Content     []byte `json:"content,omitempty"`
}

// HasHeader says whether the email already carries the header.
func (p Payload) HasHeader(name string) bool {
	return slices.ContainsFunc(p.Headers, func(header [2]string) bool { return strings.EqualFold(header[0], name) })
}

func (p Payload) Recipients() []string {
	return append(append(append([]string{}, p.To...), p.Cc...), p.Bcc...)
}

func (p Payload) Outgoing() aws.OutgoingEmail {
	text := p.Text
	if text == nil && p.HTML != nil {
		text = new(email.PlainText(*p.HTML))
	}

	return aws.OutgoingEmail{
		From:    p.From,
		To:      p.To,
		Cc:      p.Cc,
		Bcc:     p.Bcc,
		ReplyTo: p.ReplyTo,
		Subject: p.Subject,
		HTML:    p.HTML,
		Text:    text,
		Headers: p.Headers,
	}
}

// ReplyDelivery is how far a reply got: sending, sent (SES took it), delivered, or failed with SES's reason.
type ReplyDelivery struct {
	Status ReplyStatus `json:"status"`
	Detail *string     `json:"detail"`
}

type ReplyStatus string

const (
	ReplySending   ReplyStatus = "sending"
	ReplySent      ReplyStatus = "sent"
	ReplyDelivered ReplyStatus = "delivered"
	ReplyFailed    ReplyStatus = "failed"
)

// failingEvents are the events after which the email didn't reach the recipient.
var failingEvents = []EventType{BounceEvent, RejectEvent, RenderingFailureEvent}

// DeliveriesOf is how far each outbound conversation message got, from its message and the events SES reported,
// keyed by conversation message.
func DeliveriesOf(ctx context.Context, replies []ConversationMessage) (map[uuid.UUID]ReplyDelivery, error) {
	replyOf := map[uuid.UUID]uuid.UUID{}
	for _, reply := range replies {
		if reply.Kind == OutboundMessage && reply.MessageID != nil {
			replyOf[*reply.MessageID] = reply.ID
		}
	}
	deliveries := make(map[uuid.UUID]ReplyDelivery, len(replyOf))
	if len(replyOf) == 0 {
		return deliveries, nil
	}
	ids := slices.Collect(maps.Keys(replyOf))
	messages, err := model.Query[Message]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	events, err := model.Query[EmailEvent]().
		WhereIn("message_id", ids).
		WhereIn("event_type", append([]EventType{DeliveryEvent}, failingEvents...)).
		OrderBy("occurred_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	for _, message := range messages {
		deliveries[replyOf[message.ID]] = deliveryOf(&message)
	}
	for _, event := range events {
		reply := replyOf[*event.MessageID]
		switch {
		case slices.Contains(failingEvents, event.EventType):
			deliveries[reply] = ReplyDelivery{Status: ReplyFailed, Detail: event.Detail}
		case deliveries[reply].Status != ReplyFailed:
			deliveries[reply] = ReplyDelivery{Status: ReplyDelivered}
		}
	}

	return deliveries, nil
}

func deliveryOf(message *Message) ReplyDelivery {
	switch message.State {
	case Accepted:
		return ReplyDelivery{Status: ReplySent}
	case Rejected:
		return ReplyDelivery{Status: ReplyFailed, Detail: message.StateReason}
	default:
		return ReplyDelivery{Status: ReplySending}
	}
}
