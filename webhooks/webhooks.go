// Package webhooks tells customers' own systems about their workspace's activity, following Standard Webhooks
// (https://www.standardwebhooks.com).
package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/events"
	"app/models"
)

const (
	// MaxEndpoints is how many endpoints a workspace can have.
	MaxEndpoints = 10
	secretPrefix = "whsec_"
	// rememberedFor is how long a change to the endpoints can take to reach new activity.
	rememberedFor = time.Minute
)

func NewSecret() string {
	key := make([]byte, 24)
	_, _ = rand.Read(key)

	return secretPrefix + base64.StdEncoding.EncodeToString(key)
}

// Sign is the webhook-signature header: one signature for each secret, so a receiver that hasn't switched to a new
// secret yet still accepts the request.
func Sign(secrets []string, id string, at time.Time, body []byte) (string, error) {
	signatures := make([]string, len(secrets))
	for i, secret := range secrets {
		key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretPrefix))
		if err != nil {
			return "", fmt.Errorf("decode webhook secret: %w", err)
		}
		mac := hmac.New(sha256.New, key)
		fmt.Fprintf(mac, "%s.%d.%s", id, at.Unix(), body)
		signatures[i] = "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}

	return strings.Join(signatures, " "), nil
}

// Payload is the body of a request, the same wherever activity is shown to a customer's system.
func Payload(activity events.Activity) (json.RawMessage, error) {
	return json.Marshal(map[string]any{
		"type":      activity.Type,
		"timestamp": activity.OccurredAt.UTC().Format(time.RFC3339Nano),
		"data":      activity.Data,
	})
}

// Queue stores a delivery for each endpoint that listens to the activity, in the transaction that caused it.
func Queue(ctx context.Context, activity events.Activity) error {
	listening, err := listeningTo(ctx, activity.WorkspaceID, activity.Type)
	if err != nil || len(listening) == 0 {
		return err
	}
	for _, endpointID := range listening {
		if _, err := Send(ctx, activity, endpointID); err != nil {
			return err
		}
	}

	return nil
}

// Send stores and queues one delivery to one endpoint.
func Send(ctx context.Context, activity events.Activity, endpointID uuid.UUID) (models.WebhookDelivery, error) {
	payload, err := Payload(activity)
	if err != nil {
		return models.WebhookDelivery{}, err
	}
	now := date.Now(ctx)
	delivery := models.WebhookDelivery{
		WorkspaceID:   activity.WorkspaceID,
		EndpointID:    endpointID,
		EventType:     activity.Type,
		Payload:       db.NewJSON(payload),
		Status:        models.DeliveryPending,
		NextAttemptAt: &now,
		CreatedAt:     now,
	}
	if err := model.Create(ctx, &delivery); err != nil {
		return delivery, err
	}
	_, err = queue.Dispatch(ctx, Deliver{DeliveryID: delivery.ID})

	return delivery, err
}

// listeningTo is the workspace's enabled endpoints for the activity. A campaign's events come by the thousand, so
// the endpoints are remembered for a moment.
func listeningTo(ctx context.Context, workspaceID uuid.UUID, kind events.Type) ([]uuid.UUID, error) {
	listening, err := cache.Remember(ctx, cacheKey(workspaceID), rememberedFor, func(ctx context.Context) (map[events.Type][]uuid.UUID, error) {
		endpoints, err := model.Query[models.WebhookEndpoint]().WhereEq("workspace_id", workspaceID).WhereEq("enabled", true).Get(ctx)
		byType := map[events.Type][]uuid.UUID{}
		for _, endpoint := range endpoints {
			for _, kind := range endpoint.EventTypes.V {
				byType[kind] = append(byType[kind], endpoint.ID)
			}
		}

		return byType, err
	})

	return listening[kind], err
}

// Forget makes the next activity read the workspace's endpoints again.
func Forget(ctx context.Context, workspaceID uuid.UUID) error {
	return cache.Forget(ctx, cacheKey(workspaceID))
}

func cacheKey(workspaceID uuid.UUID) string { return "webhooks:" + workspaceID.String() }

func unix(at time.Time) string { return strconv.FormatInt(at.Unix(), 10) }
