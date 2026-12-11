// Package webhooks posts workspace events to the endpoints their owners registered.
package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
)

const (
	SignatureHeader = "Sesame-Signature"
	deliveriesKept  = 7 * 24 * time.Hour
)

// Notify queues a delivery to every enabled endpoint of the workspace that wants this type of event.
func Notify(ctx context.Context, workspace *models.Workspace, eventType string, eventID *uuid.UUID, data any) error {
	endpoints, err := model.Related[models.Webhook](workspace, "webhooks").Get(ctx)
	if err != nil {
		return err
	}

	for _, endpoint := range endpoints {
		if endpoint.Wants(eventType) {
			if _, err := Queue(ctx, workspace, &endpoint, eventType, eventID, data); err != nil {
				return err
			}
		}
	}

	return nil
}

func Queue(ctx context.Context, workspace *models.Workspace, endpoint *models.Webhook, eventType string, eventID *uuid.UUID, data any) (models.WebhookDelivery, error) {
	id, now := uuid.NewV7(), date.Now(ctx)
	payload, err := json.Marshal(map[string]any{
		"id":         id,
		"type":       eventType,
		"created_at": now,
		"workspace":  workspace.Slug,
		"data":       data,
	})
	if err != nil {
		return models.WebhookDelivery{}, err
	}

	delivery := models.WebhookDelivery{
		ID:          id,
		WorkspaceID: workspace.ID,
		EndpointID:  endpoint.ID,
		EventID:     eventID,
		EventType:   eventType,
		Payload:     db.JSON[json.RawMessage]{V: payload},
		Status:      models.DeliveryPending,
		CreatedAt:   now,
	}
	if err := model.Create(ctx, &delivery); err != nil {
		return delivery, err
	}
	_, err = queue.Dispatch(ctx, DeliverWebhook{DeliveryID: delivery.ID})

	return delivery, err
}

// DeliverWebhook posts one delivery, retrying a failure over about nine hours.
type DeliverWebhook struct {
	DeliveryID uuid.UUID
}

func (DeliverWebhook) JobName() string { return "deliver_webhook" }

func (DeliverWebhook) JobOptions() queue.Options {
	return queue.Options{
		Queue:   "default",
		Tries:   6,
		Backoff: []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour},
		Timeout: time.Minute,
	}
}

func (j DeliverWebhook) Handle(ctx context.Context) error {
	delivery, err := model.Find[models.WebhookDelivery](ctx, j.DeliveryID)
	if db.IsNotFound(err) || err == nil && delivery.Status != models.DeliveryPending {
		return nil
	} else if err != nil {
		return err
	}

	return deliver(ctx, &delivery)
}

func (j DeliverWebhook) Failed(ctx context.Context, _ error) error {
	_, err := model.Query[models.WebhookDelivery]().WhereEq("id", j.DeliveryID).Update(ctx, db.Values{"status": models.DeliveryFailed})

	return err
}

// deliver posts a delivery once. A 2xx marks it delivered; anything else is an error, so the job retries it.
func deliver(ctx context.Context, delivery *models.WebhookDelivery) error {
	endpoint, err := model.Find[models.Webhook](ctx, delivery.EndpointID)
	if err != nil {
		return err
	}
	secret, err := models.SecretOf(ctx, delivery.WorkspaceID)
	if err != nil {
		return err
	}
	allowPrivate, err := models.Policy[bool](ctx, "webhooks.allow_private_targets")
	if err != nil {
		return err
	}

	client := httpclient.Timeout(10 * time.Second)
	if !allowPrivate {
		client = client.Transport(PublicOnly)
	}
	body := delivery.Payload.V
	started := time.Now()
	res, sendErr := client.
		Header(SignatureHeader, Signature(secret.Signing(ctx), date.Now(ctx).Unix(), body)).
		Body(body, "application/json").
		Post(ctx, endpoint.URL)
	values := db.Values{
		"attempts":    delivery.Attempts + 1,
		"duration_ms": time.Since(started).Milliseconds(),
		"status":      models.DeliveryPending,
	}

	switch {
	case sendErr != nil:
		err = fmt.Errorf("the webhook to %s failed: %w", endpoint.URL, sendErr)
		values["last_error"] = sendErr.Error()
	case res.Status >= 300 || res.Status < 200:
		err = fmt.Errorf("the webhook to %s failed: HTTP %d", endpoint.URL, res.Status)
		values["response_code"], values["last_error"] = res.Status, "HTTP "+strconv.Itoa(res.Status)
	default:
		values["response_code"], values["last_error"] = res.Status, nil
		values["status"], values["delivered_at"] = models.DeliveryDelivered, date.Now(ctx)
	}
	if updateErr := model.Update(ctx, delivery, values); updateErr != nil {
		return updateErr
	}

	return err
}

// Signature is `t=<unix>,v1=<hex>`, with one v1 per secret that signs.
func Signature(secrets []string, timestamp int64, body []byte) string {
	t := strconv.FormatInt(timestamp, 10)
	parts := []string{"t=" + t}
	for _, secret := range secrets {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(t + "."))
		mac.Write(body)
		parts = append(parts, "v1="+hex.EncodeToString(mac.Sum(nil)))
	}

	return strings.Join(parts, ",")
}

// PublicOnly refuses to connect to anything but public addresses: webhook URLs come from customers, so they must not
// reach the server's own network. Checking the dialed address, not the resolved name, also stops DNS rebinding.
var PublicOnly = &http.Transport{
	DialContext: (&net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip, err := netip.ParseAddr(host); err != nil || !IsPublic(ip) {
				return errors.New(host + " isn't a public address")
			}
			return nil
		},
	}).DialContext,
	TLSHandshakeTimeout: 10 * time.Second,
}

func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	shared := netip.MustParsePrefix("100.64.0.0/10")

	return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) || shared.Contains(ip))
}

func Prune(ctx context.Context) error {
	_, err := model.Query[models.WebhookDelivery]().Where("created_at", "<", date.Now(ctx).Add(-deliveriesKept)).Delete(ctx)

	return err
}
