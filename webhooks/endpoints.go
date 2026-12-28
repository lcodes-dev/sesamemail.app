package webhooks

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/events"
	"app/models"
	"app/services"
)

// bothSecretsFor is how long requests are signed with the old secret too after a new one is made.
const bothSecretsFor = 24 * time.Hour

// Endpoint is what a person or the API can set of an endpoint.
type Endpoint struct {
	URL         string        `json:"url"`
	Description *string       `json:"description"`
	EventTypes  []events.Type `json:"event_types"`
	Enabled     *bool         `json:"enabled"`
}

func (f *Endpoint) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required.Message("Enter the address to send events to."), rule.Max(2000)),
		rule.Field(&f.Description, rule.Max(255)),
		rule.Field(&f.EventTypes, rule.Each(rule.In(events.Types...))),
	)
}

// Add creates an endpoint for the workspace. Its secret is in the result, to show once.
func Add(ctx context.Context, workspaceID uuid.UUID, createdBy *uuid.UUID, form Endpoint) (models.WebhookEndpoint, error) {
	if err := reachable(ctx, form.URL); err != nil {
		return models.WebhookEndpoint{}, err
	}
	count, err := model.Query[models.WebhookEndpoint]().WhereEq("workspace_id", workspaceID).Count(ctx)
	if err != nil {
		return models.WebhookEndpoint{}, err
	}
	if count >= MaxEndpoints {
		return models.WebhookEndpoint{}, invalid(fmt.Sprintf("A workspace can have up to %d endpoints.", MaxEndpoints))
	}
	kinds := form.EventTypes
	if len(kinds) == 0 {
		kinds = events.Problems
	}
	endpoint := models.WebhookEndpoint{
		WorkspaceID: workspaceID,
		URL:         form.URL,
		Description: form.Description,
		Secret:      crypt.Encrypted[string]{Value: NewSecret()},
		EventTypes:  db.NewJSON(kinds),
		Enabled:     form.Enabled == nil || *form.Enabled,
		CreatedBy:   createdBy,
	}
	if err := model.Create(ctx, &endpoint); err != nil {
		return endpoint, err
	}

	return endpoint, Forget(ctx, workspaceID)
}

// Change saves the endpoint. Turning it back on starts its record of failures afresh.
func Change(ctx context.Context, endpoint *models.WebhookEndpoint, form Endpoint) error {
	if err := reachable(ctx, form.URL); err != nil {
		return err
	}
	values := db.Values{"url": form.URL, "description": form.Description}
	if len(form.EventTypes) > 0 {
		values["event_types"] = db.NewJSON(form.EventTypes)
	}
	if form.Enabled != nil {
		values["enabled"] = *form.Enabled
		if *form.Enabled {
			values["disabled_reason"], values["failing_since"] = nil, nil
		}
	}
	if err := model.Update(ctx, endpoint, values); err != nil {
		return err
	}

	return Forget(ctx, endpoint.WorkspaceID)
}

func Remove(ctx context.Context, endpoint *models.WebhookEndpoint) error {
	if err := model.Delete(ctx, endpoint); err != nil {
		return err
	}

	return Forget(ctx, endpoint.WorkspaceID)
}

// Rotate gives the endpoint a new secret, and keeps signing with the old one too for a day.
func Rotate(ctx context.Context, endpoint *models.WebhookEndpoint) (string, error) {
	secret := NewSecret()

	return secret, model.Update(ctx, endpoint, db.Values{
		"secret":                     crypt.Encrypted[string]{Value: secret},
		"previous_secret":            crypt.Encrypted[string]{Value: endpoint.Secret.Value},
		"previous_secret_expires_at": date.Now(ctx).Add(bothSecretsFor),
	})
}

// Redeliver sends a delivery again as it was, with a fresh set of retries.
func Redeliver(ctx context.Context, delivery *models.WebhookDelivery) error {
	return later(ctx, delivery, date.Now(ctx), db.Values{"status": models.DeliveryPending, "attempts": 0, "delivered_at": nil})
}

// Test sends the endpoint a made-up bounce, which nothing in the workspace is about.
func Test(ctx context.Context, endpoint *models.WebhookEndpoint) (models.WebhookDelivery, error) {
	return Send(ctx, events.Activity{
		WorkspaceID: endpoint.WorkspaceID,
		Type:        events.EmailBounced,
		OccurredAt:  date.Now(ctx),
		Data: map[string]any{
			"test": true, "message_id": uuid.Nil(), "recipient": "bounce@" + models.SimulatorDomain, "subtype": "Permanent",
			"detail": "This is a test event from Sesame.",
		},
	}, endpoint.ID)
}

// reachable refuses an address requests could never go to. Private ones are caught when connecting.
func reachable(ctx context.Context, address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return invalid("Enter a full address, such as https://example.com/webhooks.")
	}
	if parsed.Scheme == "http" && !services.From(ctx).Sesame.AllowPrivateURLs {
		return invalid("Use an https:// address, so nobody can read the events on the way.")
	}

	return nil
}

func invalid(message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: "url", Messages: []string{message}}}}
}
