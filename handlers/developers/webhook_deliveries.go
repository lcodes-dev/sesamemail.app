package developers

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"uuid"

	"app/models"
	"app/webhooks"
)

// WebhookDeliveries sends an endpoint an earlier event again, or a test one.
type WebhookDeliveries struct{}

type SendWebhook struct {
	// DeliveryID is the delivery to repeat; without one the endpoint gets a test event.
	DeliveryID *uuid.UUID `json:"delivery_id"`
}

func (f *SendWebhook) Rules() validation.Rules { return validation.For(f) }

func (WebhookDeliveries) Store(r *web.Request) *web.Response {
	_, endpoint, err := webhookFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SendWebhook]()
	if err != nil {
		return web.Fail(err)
	}
	if form.DeliveryID == nil {
		if _, err := webhooks.Test(r, &endpoint); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Test event sent. It shows below in a moment.")

		return web.Back()
	}
	delivery, err := model.Related[models.WebhookDelivery](&endpoint, "deliveries").WhereEq("id", *form.DeliveryID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := webhooks.Redeliver(r, &delivery); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sending it again.")

	return web.Back()
}
