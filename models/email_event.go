package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/db"
	"uuid"
)

type EmailEvent struct {
	ID                  uuid.UUID                `json:"id"`
	WorkspaceID         uuid.UUID                `json:"workspace_id"`
	Region              string                   `json:"region"`
	MessageID           *uuid.UUID               `json:"message_id"`
	CampaignID          *uuid.UUID               `json:"campaign_id"`
	CampaignRecipientID *uuid.UUID               `json:"campaign_recipient_id"`
	Stream              Stream                   `json:"stream"`
	EventType           EventType                `json:"event_type"`
	Subtype             *string                  `json:"subtype"`
	Recipient           string                   `json:"recipient"`
	SesMessageID        string                   `json:"ses_message_id"`
	Detail              *string                  `json:"detail"`
	ClientRef           *string                  `json:"client_ref"`
	Payload             db.JSON[json.RawMessage] `json:"payload"`
	OccurredAt          time.Time                `json:"occurred_at"`
	ReceivedAt          time.Time                `json:"received_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
	Message   *Message   `json:"message,omitzero" model:"belongs_to"`
}

type Stream string

const (
	TransactionalStream Stream = "transactional"
	MarketingStream     Stream = "marketing"
	ExternalStream      Stream = "external"
)

type EventType string

const (
	SendEvent             EventType = "send"
	RejectEvent           EventType = "reject"
	BounceEvent           EventType = "bounce"
	ComplaintEvent        EventType = "complaint"
	DeliveryEvent         EventType = "delivery"
	DeliveryDelayEvent    EventType = "delivery_delay"
	OpenEvent             EventType = "open"
	ClickEvent            EventType = "click"
	RenderingFailureEvent EventType = "rendering_failure"
	SubscriptionEvent     EventType = "subscription"
)

var sesEventTypes = map[string]EventType{
	"Send":              SendEvent,
	"Reject":            RejectEvent,
	"Bounce":            BounceEvent,
	"Complaint":         ComplaintEvent,
	"Delivery":          DeliveryEvent,
	"DeliveryDelay":     DeliveryDelayEvent,
	"Open":              OpenEvent,
	"Click":             ClickEvent,
	"Rendering Failure": RenderingFailureEvent,
	"Subscription":      SubscriptionEvent,
}

// EventTypeFromSes reads the type SES names in an event's eventType.
func EventTypeFromSes(name string) (EventType, bool) {
	eventType, ok := sesEventTypes[name]

	return eventType, ok
}

func (e *EmailEvent) WebhookData() map[string]any {
	return map[string]any{
		"message_id":     e.MessageID,
		"ses_message_id": e.SesMessageID,
		"recipient":      e.Recipient,
		"detail":         e.Detail,
		"campaign_id":    e.CampaignID,
		"client_ref":     e.ClientRef,
		"event":          e.Payload.V,
	}
}

type InboundReceipt struct {
	ID                 string    `json:"sns_message_id" db:"sns_message_id"`
	ConnectionRegionID uuid.UUID `json:"connection_region_id"`
	ReceivedAt         time.Time `json:"received_at"`
}
