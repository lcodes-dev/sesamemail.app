// Package events holds what happens in a workspace that other parts of the app, and the customer's own systems, react to.
package events

import (
	"time"

	"uuid"
)

// Activity is one thing that happened to a workspace's email, contacts, inboxes or campaigns. Its listeners run in
// the transaction that caused it, so nobody hears about something that was rolled back.
type Activity struct {
	WorkspaceID uuid.UUID
	Type        Type
	OccurredAt  time.Time
	// ContactID is the contact it's about, when there's one.
	ContactID *uuid.UUID
	Data      map[string]any
}

func (Activity) AtDispatch() bool { return true }

type Type string

const (
	EmailSent           Type = "email.sent"
	EmailDelivered      Type = "email.delivered"
	EmailDelayed        Type = "email.delivery_delayed"
	EmailBounced        Type = "email.bounced"
	EmailComplained     Type = "email.complained"
	EmailRejected       Type = "email.rejected"
	EmailFailed         Type = "email.failed"
	EmailOpened         Type = "email.opened"
	EmailClicked        Type = "email.clicked"
	ContactSubscribed   Type = "contact.subscribed"
	ContactConfirmed    Type = "contact.confirmed"
	ContactUnsubscribed Type = "contact.unsubscribed"
	// ContactTracked is something the customer's own product reported. It isn't offered to webhooks, which would only
	// tell them what they said themselves.
	ContactTracked Type = "contact.tracked"
	// AutomationStep is what an automation tells the customer's app when it gets to a webhook step.
	AutomationStep       Type = "automation.step"
	InboundReceived      Type = "inbound.received"
	CampaignStarted      Type = "campaign.started"
	CampaignPaused       Type = "campaign.paused"
	CampaignCompleted    Type = "campaign.completed"
	ProviderStatusChange Type = "deliverability.provider_status_changed"
)

// Types are every activity a webhook endpoint can listen to, in the order they're offered.
var Types = []Type{
	EmailSent, EmailDelivered, EmailDelayed, EmailBounced, EmailComplained, EmailRejected, EmailFailed, EmailOpened,
	EmailClicked, ContactSubscribed, ContactConfirmed, ContactUnsubscribed, InboundReceived, CampaignStarted,
	CampaignPaused, CampaignCompleted, ProviderStatusChange,
}

// Problems are what a new webhook endpoint listens to unless told otherwise: what an app must act on to keep its own
// records right.
var Problems = []Type{EmailBounced, EmailComplained, EmailRejected, EmailFailed, ContactUnsubscribed}
