package models

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/events"
)

type EmailEvent struct {
	ID                  uuid.UUID  `json:"id"`
	WorkspaceID         uuid.UUID  `json:"workspace_id"`
	Region              string     `json:"region"`
	MessageID           *uuid.UUID `json:"message_id"`
	CampaignID          *uuid.UUID `json:"campaign_id"`
	CampaignRecipientID *uuid.UUID `json:"campaign_recipient_id"`
	Stream              Stream     `json:"stream"`
	EventType           EventType  `json:"event_type"`
	Subtype             *string    `json:"subtype"`
	Recipient           string     `json:"recipient"`
	SesMessageID        string     `json:"ses_message_id"`
	Provider            *Provider  `json:"provider"`
	// Machine is an open or click made by a mail app or security scanner, not the person.
	Machine bool    `json:"machine"`
	Detail  *string `json:"detail"`
	// Dedicated says whether it left from one of the customer's own IPs, when they have some.
	Dedicated *bool `json:"dedicated"`
	// Refusal is why the provider refused or delayed it, when that wasn't about the address.
	Refusal    *Refusal                 `json:"refusal"`
	ClientRef  *string                  `json:"client_ref"`
	Payload    db.JSON[json.RawMessage] `json:"payload"`
	OccurredAt time.Time                `json:"occurred_at"`
	ReceivedAt time.Time                `json:"received_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
	Message   *Message   `json:"message,omitzero" model:"belongs_to"`
}

// activityTypes are the events customers' own systems can hear about, by what SES calls them.
var activityTypes = map[EventType]events.Type{
	SendEvent:             events.EmailSent,
	DeliveryEvent:         events.EmailDelivered,
	DeliveryDelayEvent:    events.EmailDelayed,
	BounceEvent:           events.EmailBounced,
	ComplaintEvent:        events.EmailComplained,
	RejectEvent:           events.EmailRejected,
	RenderingFailureEvent: events.EmailFailed,
	OpenEvent:             events.EmailOpened,
	ClickEvent:            events.EmailClicked,
}

// Activity is the event as the workspace's own systems see it, through webhooks and the API.
func (e *EmailEvent) Activity(contactID *uuid.UUID) (events.Activity, bool) {
	kind, ok := activityTypes[e.EventType]

	return events.Activity{
		WorkspaceID: e.WorkspaceID,
		Type:        kind,
		OccurredAt:  e.OccurredAt,
		ContactID:   contactID,
		Data: map[string]any{
			"message_id": e.MessageID, "ses_message_id": e.SesMessageID, "recipient": e.Recipient, "source": e.Stream,
			"campaign_id": e.CampaignID, "client_ref": e.ClientRef, "region": e.Region, "subtype": e.Subtype, "detail": e.Detail, "provider": e.Provider,
			"machine": e.Machine,
		},
	}, ok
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

type InboundReceipt struct {
	ID                 string    `json:"sns_message_id" db:"sns_message_id"`
	ConnectionRegionID uuid.UUID `json:"connection_region_id"`
	ReceivedAt         time.Time `json:"received_at"`
}

// EventCount is how many events of one type exist in a campaign or workspace view.
type EventCount struct {
	EventType EventType `json:"event_type"`
	Count     int64     `json:"count"`
}

// Metric is one count over the last 24 hours: its total, the total the day before, and an hourly series, oldest first.
type Metric struct {
	Total  int64   `json:"total"`
	Before int64   `json:"before"`
	Hourly []int64 `json:"hourly"`
}

type Stats struct {
	Sent       Metric `json:"sent"`
	Delivered  Metric `json:"delivered"`
	Bounced    Metric `json:"bounced"`
	Complained Metric `json:"complained"`
}

type hourCount struct {
	EventType EventType
	HoursAgo  int
	Count     int64
}

// StatsOf is the last 48 hours of sends, deliveries, bounces and complaints for one workspace, or for every workspace
// when workspaceID is nil.
func StatsOf(ctx context.Context, workspaceID *uuid.UUID) (Stats, error) {
	now := date.Now(ctx)
	counts, err := db.Select[hourCount](ctx, `
		select event_type, floor(extract(epoch from (?::timestamptz - occurred_at)) / 3600)::int as hours_ago,
		       count(*) as count
		from email_events
		where occurred_at > ?
		  and (workspace_id = ? or ?::uuid is null)
		  and event_type in (?, ?, ?, ?)
		group by 1, 2`,
		now, now.Add(-48*time.Hour), workspaceID, workspaceID, SendEvent, DeliveryEvent, BounceEvent, ComplaintEvent)
	s := Stats{}
	metrics := map[EventType]*Metric{
		SendEvent:      &s.Sent,
		DeliveryEvent:  &s.Delivered,
		BounceEvent:    &s.Bounced,
		ComplaintEvent: &s.Complained,
	}
	for _, m := range metrics {
		m.Hourly = make([]int64, 24)
	}
	for _, c := range counts {
		m := metrics[c.EventType]
		if c.HoursAgo >= 0 && c.HoursAgo < 24 {
			m.Total += c.Count
			m.Hourly[23-c.HoursAgo] += c.Count
		} else {
			m.Before += c.Count
		}
	}

	return s, err
}

// EventFilter narrows the events page. Source is how the email went out: "api", "campaign", "inbox" or "direct"
// (SMTP or an AWS SDK, straight through SES). ApiKeyID keeps only what one key sent.
type EventFilter struct {
	EventType EventType  `json:"event_type"`
	Recipient string     `json:"recipient" transform:"lowercase"`
	Source    string     `json:"source"`
	ApiKeyID  *uuid.UUID `json:"api_key"`
}

func (f EventFilter) Apply(q *model.Builder[EmailEvent]) *model.Builder[EmailEvent] {
	return q.
		When(f.EventType != "", func(q *model.Builder[EmailEvent]) *model.Builder[EmailEvent] {
			return q.WhereEq("event_type", f.EventType)
		}).
		When(f.Recipient != "", func(q *model.Builder[EmailEvent]) *model.Builder[EmailEvent] {
			return q.WhereEq("recipient", strings.ToLower(f.Recipient))
		}).
		When(f.Source == "direct", func(q *model.Builder[EmailEvent]) *model.Builder[EmailEvent] {
			return q.WhereEq("stream", ExternalStream)
		}).
		When(f.Source == string(FromAPI) || f.Source == string(FromCampaign) || f.Source == string(FromInbox), func(q *model.Builder[EmailEvent]) *model.Builder[EmailEvent] {
			return q.WhereRelationEq("message", "source", f.Source)
		}).
		When(f.ApiKeyID != nil, func(q *model.Builder[EmailEvent]) *model.Builder[EmailEvent] {
			return q.WhereRelationEq("message", "api_key_id", *f.ApiKeyID)
		})
}
