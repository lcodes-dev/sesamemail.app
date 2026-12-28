package models

import (
	"encoding/json"
	"slices"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"uuid"

	"app/events"
)

// WebhookEndpoint is an address of the customer's that hears about the workspace's activity.
type WebhookEndpoint struct {
	ID          uuid.UUID               `json:"id"`
	WorkspaceID uuid.UUID               `json:"workspace_id"`
	URL         string                  `json:"url" db:"url"`
	Description *string                 `json:"description"`
	Secret      crypt.Encrypted[string] `json:"-"`
	// PreviousSecret still signs requests until it expires, so rotating doesn't break the receiving side.
	PreviousSecret          *crypt.Encrypted[string] `json:"-"`
	PreviousSecretExpiresAt *time.Time               `json:"previous_secret_expires_at"`
	EventTypes              db.JSON[[]events.Type]   `json:"event_types"`
	Enabled                 bool                     `json:"enabled" db:",default"`
	DisabledReason          *string                  `json:"disabled_reason"`
	// FailingSince is when the deliveries started failing without a single success since.
	FailingSince *time.Time `json:"failing_since"`
	CreatedBy    *uuid.UUID `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Workspace  *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	Deliveries []WebhookDelivery `json:"deliveries,omitzero" model:"has_many,foreign_key=endpoint_id"`
}

func (e *WebhookEndpoint) ListensTo(kind events.Type) bool {
	return slices.Contains(e.EventTypes.V, kind)
}

// Secrets are what requests are signed with now, the current one first.
func (e *WebhookEndpoint) Secrets(now time.Time) []string {
	secrets := []string{e.Secret.Value}
	if e.PreviousSecret != nil && e.PreviousSecretExpiresAt != nil && e.PreviousSecretExpiresAt.After(now) {
		secrets = append(secrets, e.PreviousSecret.Value)
	}

	return secrets
}

// WebhookDelivery is one activity on its way to one endpoint.
type WebhookDelivery struct {
	ID          uuid.UUID                `json:"id"`
	WorkspaceID uuid.UUID                `json:"workspace_id"`
	EndpointID  uuid.UUID                `json:"endpoint_id"`
	EventType   events.Type              `json:"event_type"`
	Payload     db.JSON[json.RawMessage] `json:"payload"`
	Status      DeliveryStatus           `json:"status"`
	Attempts    int                      `json:"attempts"`
	// NextAttemptAt is when the delivery is due; a sweep picks it up if its job got lost.
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	StatusCode    *int       `json:"status_code"`
	Error         *string    `json:"error"`
	Response      *string    `json:"response"`
	CreatedAt     time.Time  `json:"created_at"`
	DeliveredAt   *time.Time `json:"delivered_at"`

	Endpoint *WebhookEndpoint `json:"endpoint,omitzero" model:"belongs_to"`
}

type DeliveryStatus string

const (
	DeliveryPending DeliveryStatus = "pending"
	DeliverySent    DeliveryStatus = "delivered"
	DeliveryFailed  DeliveryStatus = "failed"
)
