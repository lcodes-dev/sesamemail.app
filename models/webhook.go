package models

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"uuid"
)

// Webhook is an endpoint the workspace posts events to.
type Webhook struct {
	ID          uuid.UUID         `json:"id"`
	WorkspaceID uuid.UUID         `json:"workspace_id"`
	URL         string            `json:"url" db:"url"`
	EventTypes  db.JSON[[]string] `json:"event_types"`
	Enabled     bool              `json:"enabled" db:",default"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`

	Workspace  *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	Deliveries []WebhookDelivery `json:"deliveries,omitzero" model:"has_many,foreign_key=endpoint_id"`
}

func (Webhook) TableName() string { return "webhook_endpoints" }

func (w *Webhook) Wants(eventType string) bool {
	return w.Enabled && slices.Contains(w.EventTypes.V, eventType)
}

type WebhookSecret struct {
	ID                uuid.UUID                `json:"workspace_id" db:"workspace_id"`
	Secret            crypt.Encrypted[string]  `json:"-"`
	PreviousSecret    *crypt.Encrypted[string] `json:"-"`
	PreviousExpiresAt *time.Time               `json:"previous_expires_at"`
	RotatedAt         *time.Time               `json:"rotated_at"`
}

// rotationOverlap keeps the old secret signing after a rotation, so receivers have a day to switch.
const rotationOverlap = 24 * time.Hour

// SecretOf is the workspace's webhook secret, created the first time anyone asks for it.
func SecretOf(ctx context.Context, workspaceID uuid.UUID) (WebhookSecret, error) {
	secret, _, err := model.FirstOrCreate[WebhookSecret](ctx,
		db.Values{"workspace_id": workspaceID},
		db.Values{"secret": generateSecret()},
	)

	return secret, err
}

// RotateSecret replaces the workspace's secret and returns the new one, which is shown once.
func RotateSecret(ctx context.Context, workspaceID uuid.UUID) (string, error) {
	secret, err := SecretOf(ctx, workspaceID)
	if err != nil {
		return "", err
	}

	fresh, now := generateSecret(), date.Now(ctx)
	err = model.Update(ctx, &secret, db.Values{
		"secret":              fresh,
		"previous_secret":     secret.Secret.Value,
		"previous_expires_at": now.Add(rotationOverlap),
		"rotated_at":          now,
	})

	return fresh, err
}

// Signing lists every secret that signs right now: the current one, and the previous one during the overlap.
func (s *WebhookSecret) Signing(ctx context.Context) []string {
	secrets := []string{s.Secret.Value}
	if s.PreviousSecret != nil && s.PreviousExpiresAt != nil && date.Now(ctx).Before(*s.PreviousExpiresAt) {
		secrets = append(secrets, s.PreviousSecret.Value)
	}

	return secrets
}

func generateSecret() string {
	return "whsec_" + str.Random(32)
}

type WebhookDelivery struct {
	ID           uuid.UUID                `json:"id"`
	WorkspaceID  uuid.UUID                `json:"workspace_id"`
	EndpointID   uuid.UUID                `json:"endpoint_id"`
	EventID      *uuid.UUID               `json:"event_id"`
	EventType    string                   `json:"event_type"`
	Payload      db.JSON[json.RawMessage] `json:"payload"`
	Status       DeliveryStatus           `json:"status"`
	Attempts     int32                    `json:"attempts" db:",default"`
	ResponseCode *int32                   `json:"response_code"`
	DurationMs   *int32                   `json:"duration_ms"`
	LastError    *string                  `json:"last_error"`
	CreatedAt    time.Time                `json:"created_at"`
	DeliveredAt  *time.Time               `json:"delivered_at"`

	Endpoint *Webhook `json:"endpoint,omitzero" model:"belongs_to,foreign_key=endpoint_id"`
}

type DeliveryStatus string

const (
	DeliveryPending   DeliveryStatus = "pending"
	DeliveryDelivered DeliveryStatus = "delivered"
	DeliveryFailed    DeliveryStatus = "failed"
)
