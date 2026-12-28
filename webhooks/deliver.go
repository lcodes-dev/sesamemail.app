package webhooks

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"uuid"

	"app/models"
	"app/notifications"
	"app/services"
)

const (
	// atOnce keeps one slow endpoint from taking every worker.
	atOnce         = 10
	responseKept   = 1 << 10
	disableAfter   = 5 * 24 * time.Hour
	deliveriesKept = 30 * 24 * time.Hour
	// lostAfter is how late a due delivery is before its job counts as lost.
	lostAfter = 5 * time.Minute
)

// retries are the waits after each failed attempt, as Standard Webhooks advises: more than a day in all.
var retries = []time.Duration{
	5 * time.Second, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour, 10 * time.Hour, 10 * time.Hour,
}

// Deliver makes the next attempt of one delivery.
type Deliver struct {
	DeliveryID uuid.UUID
}

func (Deliver) JobName() string { return "webhooks.deliver" }

func (Deliver) JobOptions() queue.Options {
	return queue.Options{Tries: 5, Backoff: []time.Duration{10 * time.Second}, Timeout: 30 * time.Second}
}

func (j Deliver) Handle(ctx context.Context) error {
	delivery, err := model.Query[models.WebhookDelivery]().With("endpoint").WhereEq("id", j.DeliveryID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	now := date.Now(ctx)
	if delivery.Status != models.DeliveryPending || delivery.NextAttemptAt != nil && delivery.NextAttemptAt.After(now) {
		return nil
	}
	if !delivery.Endpoint.Enabled {
		return model.Update(ctx, &delivery, db.Values{
			"status": models.DeliveryFailed, "next_attempt_at": nil, "error": "The endpoint is off.",
		})
	}
	release, free, err := takeTurn(ctx, delivery.EndpointID)
	if err != nil {
		return err
	}
	if !free {
		return later(ctx, &delivery, now.Add(5*time.Second), nil)
	}
	defer release()

	return settle(ctx, &delivery, attempt(ctx, &delivery, now), now)
}

// takeTurn counts the requests an endpoint is still answering. The count expires on its own, so a worker that died
// doesn't hold a place forever.
func takeTurn(ctx context.Context, endpointID uuid.UUID) (release func(), free bool, err error) {
	key := "webhooks:answering:" + endpointID.String()
	answering, err := cache.IncrementOrAdd(ctx, key, 1, time.Minute)
	if err != nil {
		return nil, false, err
	}
	release = func() { _, _, _ = cache.Increment(context.WithoutCancel(ctx), key, -1) }
	if answering > atOnce {
		release()
		return nil, false, nil
	}

	return release, true, nil
}

type outcome struct {
	status   int
	response string
	failure  string
}

func (o outcome) delivered() bool { return o.failure == "" && o.status >= 200 && o.status < 300 }

func attempt(ctx context.Context, delivery *models.WebhookDelivery, now time.Time) outcome {
	id := delivery.ID.String()
	body := []byte(delivery.Payload.V)
	signature, err := Sign(delivery.Endpoint.Secrets(now), id, now, body)
	if err != nil {
		return outcome{failure: err.Error()}
	}
	res, err := services.From(ctx).Outbound.
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }).
		Header("webhook-id", id).
		Header("webhook-timestamp", unix(now)).
		Header("webhook-signature", signature).
		Body(body, "application/json").
		Stream(ctx, http.MethodPost, delivery.Endpoint.URL)
	if err != nil {
		return outcome{failure: err.Error()}
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, responseKept))

	return outcome{status: res.StatusCode, response: readable(answer)}
}

// readable is what of an endpoint's answer can be stored and shown as text.
func readable(answer []byte) string {
	text := strings.ReplaceAll(strings.ToValidUTF8(string(answer), ""), "\x00", "")
	if !utf8.ValidString(text) {
		return ""
	}

	return text
}

// settle records the attempt, and gives a failed delivery its next one or gives up on it.
func settle(ctx context.Context, delivery *models.WebhookDelivery, got outcome, now time.Time) error {
	failure := got.failure
	if failure == "" && !got.delivered() {
		failure = fmt.Sprintf("The endpoint answered %d.", got.status)
	}
	values := db.Values{
		"attempts": delivery.Attempts + 1, "status_code": nil, "error": models.OptionalString(failure), "response": models.OptionalString(got.response),
	}
	if got.status != 0 {
		values["status_code"] = got.status
	}
	if got.delivered() {
		values["status"], values["delivered_at"], values["next_attempt_at"] = models.DeliverySent, now, nil
		if err := model.Update(ctx, delivery, values); err != nil {
			return err
		}
		return stillWorks(ctx, delivery.Endpoint)
	}
	if err := failing(ctx, delivery.Endpoint, got.status, now); err != nil {
		return err
	}
	if delivery.Attempts >= len(retries) || got.status == http.StatusGone {
		values["status"], values["next_attempt_at"] = models.DeliveryFailed, nil
		return model.Update(ctx, delivery, values)
	}

	return later(ctx, delivery, now.Add(jittered(retries[delivery.Attempts])), values)
}

// later leaves the delivery for another job at the given time.
func later(ctx context.Context, delivery *models.WebhookDelivery, at time.Time, values db.Values) error {
	if values == nil {
		values = db.Values{}
	}
	values["next_attempt_at"] = at

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, delivery, values); err != nil {
			return err
		}
		_, err := queue.DelayUntil(at).Dispatch(ctx, Deliver{DeliveryID: delivery.ID})

		return err
	})
}

// jittered spreads the retries of deliveries that failed together by ±10%.
func jittered(wait time.Duration) time.Duration {
	return time.Duration(float64(wait) * (0.9 + 0.2*rand.Float64()))
}

func stillWorks(ctx context.Context, endpoint *models.WebhookEndpoint) error {
	if endpoint.FailingSince == nil {
		return nil
	}

	return model.Update(ctx, endpoint, db.Values{"failing_since": nil})
}

// failing turns an endpoint off once it asked for that with 410 Gone, or answered nothing right for days.
func failing(ctx context.Context, endpoint *models.WebhookEndpoint, status int, now time.Time) error {
	if endpoint.FailingSince == nil && status != http.StatusGone {
		return model.Update(ctx, endpoint, db.Values{"failing_since": now})
	}
	reason := ""
	switch {
	case status == http.StatusGone:
		reason = "It answered 410 Gone, which asks Sesame to stop."
	case now.Sub(*endpoint.FailingSince) >= disableAfter:
		reason = "Every request failed for 5 days."
	default:
		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		disabled, err := model.Query[models.WebhookEndpoint]().WhereEq("id", endpoint.ID).WhereEq("enabled", true).
			Update(ctx, db.Values{"enabled": false, "disabled_reason": reason})
		if err != nil || disabled == 0 {
			return err
		}
		if err := Forget(ctx, endpoint.WorkspaceID); err != nil {
			return err
		}
		workspace, err := model.Find[models.Workspace](ctx, endpoint.WorkspaceID)
		if err != nil {
			return err
		}
		url, err := urls.Route(ctx, "webhooks.show", "workspace", workspace.Slug, "webhook", endpoint.ID.String())
		if err != nil {
			return err
		}

		return notifications.TellOwners(ctx, &workspace, notifications.Notice{
			Subject: "Sesame stopped sending webhooks to " + endpoint.URL,
			Title:   "A webhook endpoint is off",
			Body: []string{
				"Sesame stopped sending " + workspace.Name + "'s events to " + endpoint.URL + ". " + reason,
				"Fix the endpoint, then turn it back on. Events from the last 30 days can be sent again from its page.",
			},
			Action: "Open the endpoint",
			URL:    url,
		})
	})
}

// RequeueLost dispatches again the deliveries whose job got lost.
func RequeueLost(ctx context.Context) error {
	now := date.Now(ctx)
	lost, err := model.Query[models.WebhookDelivery]().
		WhereEq("status", models.DeliveryPending).
		Where("next_attempt_at", "<", now.Add(-lostAfter)).
		Limit(1000).
		Get(ctx)
	if err != nil {
		return err
	}
	for i := range lost {
		if err := later(ctx, &lost[i], now, nil); err != nil {
			return err
		}
	}

	return nil
}

// Prune drops deliveries nobody will look at any more.
func Prune(ctx context.Context) error {
	_, err := model.Query[models.WebhookDelivery]().Where("created_at", "<", date.Now(ctx).Add(-deliveriesKept)).Delete(ctx)

	return err
}
