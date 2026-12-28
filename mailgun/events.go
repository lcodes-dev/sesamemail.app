package mailgun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"uuid"

	"app/dns"
	"app/models"
)

// Query is what an app asks for: which events, from which emails, in which order, and after which one.
type Query struct {
	Events    []string  `json:"events,omitempty"`
	Tags      []string  `json:"tags,omitempty"`
	Recipient string    `json:"recipient,omitempty"`
	Begin     time.Time `json:"begin"`
	End       time.Time `json:"end"`
	Ascending bool      `json:"ascending"`
	Limit     int       `json:"limit"`
	AfterAt   time.Time `json:"after_at"`
	AfterID   uuid.UUID `json:"after_id"`
}

// Token holds the whole query, so the next page needs nothing else.
func (q Query) Token() string {
	encoded, _ := json.Marshal(q)

	return base64.RawURLEncoding.EncodeToString(encoded)
}

func QueryOf(token string) (Query, error) {
	var query Query
	encoded, err := base64.RawURLEncoding.DecodeString(token)
	if err == nil {
		err = json.Unmarshal(encoded, &query)
	}

	return query, err
}

// Event is one thing that happened to an email, as Mailgun tells it.
type Event struct {
	ID              string            `json:"id"`
	Event           string            `json:"event"`
	Timestamp       float64           `json:"timestamp"`
	LogLevel        string            `json:"log-level"`
	Severity        string            `json:"severity,omitempty"`
	Reason          string            `json:"reason,omitempty"`
	Recipient       string            `json:"recipient"`
	RecipientDomain string            `json:"recipient-domain"`
	URL             string            `json:"url,omitempty"`
	Tags            []string          `json:"tags"`
	UserVariables   map[string]string `json:"user-variables"`
	Message         Message           `json:"message"`
	DeliveryStatus  *DeliveryStatus   `json:"delivery-status,omitempty"`

	at time.Time
	id uuid.UUID
}

// At is where the event stands in the order of a page.
func (e Event) At() (time.Time, uuid.UUID) { return e.at, e.id }

type Message struct {
	Headers map[string]string `json:"headers"`
}

type DeliveryStatus struct {
	Code         int    `json:"code"`
	EnhancedCode string `json:"enhanced-code,omitempty"`
	Message      string `json:"message"`
	Description  string `json:"description"`
}

// kinds are the events of SES and Sesame that each of Mailgun's stands for.
var kinds = map[string][]string{
	"accepted":     {string(models.SendEvent)},
	"delivered":    {string(models.DeliveryEvent)},
	"opened":       {string(models.OpenEvent)},
	"clicked":      {string(models.ClickEvent)},
	"complained":   {string(models.ComplaintEvent)},
	"failed":       {string(models.BounceEvent), string(models.DeliveryDelayEvent), string(models.RejectEvent), notSent},
	"unsubscribed": {left},
}

const (
	// notSent is somebody Sesame left out, because their address can't or mustn't get email.
	notSent = "not_sent"
	left    = "left"
)

type happened struct {
	ID         uuid.UUID
	Kind       string
	Subtype    *string
	Recipient  string
	Detail     *string
	Payload    db.JSON[json.RawMessage]
	OccurredAt time.Time
	Email      db.JSON[models.Relayed]
	Reference  string
}

// Events are the workspace's events from emails an app sent for the domain.
func Events(ctx context.Context, workspaceID uuid.UUID, domain string, query Query) ([]Event, error) {
	wanted := []string{}
	for name, of := range kinds {
		if len(query.Events) == 0 || slices.Contains(query.Events, name) {
			wanted = append(wanted, of...)
		}
	}
	if len(wanted) == 0 {
		return []Event{}, nil
	}
	tags, err := json.Marshal(append([]string{}, query.Tags...))
	if err != nil {
		return nil, err
	}
	order, beyond := "asc", ">"
	if !query.Ascending {
		order, beyond = "desc", "<"
	}
	after, args := "", []any{
		workspaceID, query.Begin, query.End,
		workspaceID, query.Begin, query.End,
		workspaceID, query.Begin, query.End,
		domain, db.In(wanted), string(tags), query.Recipient, query.Recipient,
	}
	if !query.AfterAt.IsZero() {
		after = "and (occurred_at, id) " + beyond + " (?::timestamptz, ?::uuid)"
		args = append(args, query.AfterAt, query.AfterID)
	}
	rows, err := db.Select[happened](ctx, `
		select * from (
			select email_events.id, email_events.event_type as kind, email_events.subtype, email_events.recipient, email_events.detail,
			       email_events.payload, email_events.occurred_at,
			       coalesce(relayed_emails.content - array['html', 'text', 'files'], messages.relayed) as email,
			       coalesce(campaign_recipients.reference, messages.relayed->>'id', '') as reference
			from email_events
			left join campaign_recipients on campaign_recipients.id = email_events.campaign_recipient_id
			left join relayed_emails on relayed_emails.id = campaign_recipients.relayed_email_id
			left join messages on messages.id = email_events.message_id
			where email_events.workspace_id = ? and email_events.occurred_at >= ? and email_events.occurred_at <= ?
			  and (relayed_emails.id is not null or messages.relayed is not null)
			union all
			select campaign_recipients.id, '`+notSent+`', coalesce(suppressions.reason, campaign_recipients.last_error), campaign_recipients.email,
			       coalesce(suppressions.detail, campaign_recipients.last_error), '{}'::jsonb, campaign_recipients.updated_at,
			       relayed_emails.content - array['html', 'text', 'files'], coalesce(campaign_recipients.reference, '')
			from campaign_recipients
			join relayed_emails on relayed_emails.id = campaign_recipients.relayed_email_id
			left join suppressions on suppressions.workspace_id = campaign_recipients.workspace_id and suppressions.email = campaign_recipients.email
			where campaign_recipients.workspace_id = ? and campaign_recipients.updated_at >= ? and campaign_recipients.updated_at <= ?
			  and campaign_recipients.status = 'skipped'
			union all
			select relay_opt_outs.id, '`+left+`', null, relay_opt_outs.email, null, '{}'::jsonb, relay_opt_outs.created_at,
			       relayed_emails.content - array['html', 'text', 'files'], coalesce(campaign_recipients.reference, '')
			from relay_opt_outs
			join campaign_recipients on campaign_recipients.id = relay_opt_outs.campaign_recipient_id
			join relayed_emails on relayed_emails.id = campaign_recipients.relayed_email_id
			where relay_opt_outs.workspace_id = ? and relay_opt_outs.created_at >= ? and relay_opt_outs.created_at <= ?
		) happened
		where email->>'domain' = ? and kind in (?) and coalesce(nullif(email->'tags', 'null'), '[]') @> ?::jsonb
		  and (? = '' or recipient = ?) `+after+`
		order by occurred_at `+order+`, id `+order+` limit ?`, append(args, query.Limit)...)
	if err != nil {
		return nil, err
	}
	events := make([]Event, len(rows))
	for i, row := range rows {
		events[i] = row.event()
	}

	return events, nil
}

// Codes Mailgun answers with when it doesn't try: apps take these addresses off their lists.
const (
	suppressedBounce       = 605
	suppressedUnsubscribed = 606
	suppressedComplaint    = 607
	noMailServer           = 498
)

var enhancedCode = regexp.MustCompile(`\b[245]\.\d{1,3}\.\d{1,3}\b`)
var smtpCode = regexp.MustCompile(`\b[245]\d\d\b`)

func (h happened) event() Event {
	email := h.Email.V
	event := Event{
		ID: h.ID.String(), Timestamp: float64(h.OccurredAt.UnixMilli()) / 1000, LogLevel: "info",
		Recipient: h.Recipient, RecipientDomain: dns.DomainOf(h.Recipient),
		Tags: append([]string{}, email.Tags...), UserVariables: email.Variables,
		at: h.OccurredAt, id: h.ID,
		Message: Message{Headers: map[string]string{"message-id": strings.Trim(h.Reference, "<>")}},
	}
	if event.UserVariables == nil {
		event.UserVariables = map[string]string{}
	}
	for name, of := range kinds {
		if slices.Contains(of, h.Kind) {
			event.Event = name
		}
	}
	switch {
	case h.Kind == string(models.DeliveryEvent):
		event.DeliveryStatus = &DeliveryStatus{Code: 250, Message: "OK"}
	case h.Kind == string(models.ClickEvent):
		event.URL = h.link()
	case event.Event == "failed":
		event.LogLevel, event.Severity, event.Reason = "error", "permanent", "bounce"
		event.DeliveryStatus = h.refusal()
		switch {
		case h.Kind == string(models.DeliveryDelayEvent):
			event.LogLevel, event.Severity, event.Reason = "warn", "temporary", "generic"
		case h.Kind == notSent && event.DeliveryStatus.Code != noMailServer:
			event.Reason = "suppress-" + map[int]string{
				suppressedBounce: "bounce", suppressedComplaint: "complaint", suppressedUnsubscribed: "unsubscribe",
			}[event.DeliveryStatus.Code]
		}
	}

	return event
}

func (h happened) refusal() *DeliveryStatus {
	message, reason := "", ""
	if h.Detail != nil {
		message = *h.Detail
	}
	if h.Subtype != nil {
		reason = *h.Subtype
	}
	status := &DeliveryStatus{Code: 550, Message: message, EnhancedCode: enhancedCode.FindString(message)}
	if h.Kind == notSent {
		switch models.SuppressionReason(reason) {
		case models.Bounced:
			status.Code, status.Message = suppressedBounce, "Not delivering to previously bounced address"
		case models.Complained:
			status.Code, status.Message = suppressedComplaint, "Not delivering to a user who marked your messages as spam"
		case models.Manual, "unsubscribed":
			status.Code, status.Message = suppressedUnsubscribed, "Not delivering to unsubscribed address"
		default:
			status.Code = noMailServer
		}
		return status
	}
	if code, err := strconv.Atoi(smtpCode.FindString(enhancedCode.ReplaceAllString(message, ""))); err == nil {
		status.Code = code
	} else if h.Kind == string(models.DeliveryDelayEvent) {
		status.Code = 450
	}

	return status
}

func (h happened) link() string {
	var payload struct {
		Click struct {
			Link string `json:"link"`
		} `json:"click"`
	}
	_ = json.Unmarshal(h.Payload.V, &payload)

	return payload.Click.Link
}
