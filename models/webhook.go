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

// EndpointHealth is an endpoint with the deliveries of the last day that it hasn't accepted yet.
type EndpointHealth struct {
	ID            uuid.UUID         `json:"id"`
	URL           string            `json:"url" db:"url"`
	EventTypes    db.JSON[[]string] `json:"event_types"`
	Enabled       bool              `json:"enabled"`
	Waiting       int64             `json:"waiting"`
	LastCode      *int              `json:"last_code"`
	LastAttemptAt *time.Time        `json:"last_attempt_at"`
	WaitingSince  *time.Time        `json:"waiting_since"`
}

func (e EndpointHealth) Failing() bool {
	return e.Enabled && e.Waiting > 0
}

func HealthOf(ctx context.Context, workspaceID uuid.UUID) ([]EndpointHealth, error) {
	return db.Select[EndpointHealth](ctx, `
		select webhook_endpoints.id, webhook_endpoints.url, webhook_endpoints.event_types, webhook_endpoints.enabled,
		       count(webhook_deliveries.id) filter (
		           where webhook_deliveries.status <> ? and webhook_deliveries.attempts > 0
		       ) as waiting,
		       (select response_code from webhook_deliveries latest
		        where latest.endpoint_id = webhook_endpoints.id and latest.attempts > 0
		        order by latest.created_at desc limit 1) as last_code,
		       max(webhook_deliveries.created_at) as last_attempt_at,
		       min(webhook_deliveries.created_at) filter (
		           where webhook_deliveries.status <> ? and webhook_deliveries.attempts > 0
		       ) as waiting_since
		from webhook_endpoints
		left join webhook_deliveries on webhook_deliveries.endpoint_id = webhook_endpoints.id
		    and webhook_deliveries.created_at >= ?
		where webhook_endpoints.workspace_id = ?
		group by webhook_endpoints.id
		order by webhook_endpoints.created_at`,
		DeliveryDelivered, DeliveryDelivered, date.Now(ctx).Add(-24*time.Hour), workspaceID)
}

func FailingCount(ctx context.Context, workspaceID uuid.UUID) (int, error) {
	endpoints, err := HealthOf(ctx, workspaceID)

	return len(slices.DeleteFunc(endpoints, func(e EndpointHealth) bool { return !e.Failing() })), err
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

// RotateSecret replaces the workspace's secret.
func RotateSecret(ctx context.Context, workspaceID uuid.UUID) error {
	secret, err := SecretOf(ctx, workspaceID)
	if err != nil {
		return err
	}

	now := date.Now(ctx)
	return model.Update(ctx, &secret, db.Values{
		"secret":              generateSecret(),
		"previous_secret":     secret.Secret.Value,
		"previous_expires_at": now.Add(rotationOverlap),
		"rotated_at":          now,
	})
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
