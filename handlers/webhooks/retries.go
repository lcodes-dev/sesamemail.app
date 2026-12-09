package webhooks

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/models"
	"app/webhooks"
)

type Retries struct{}

// Store sends an endpoint's failed deliveries again now, instead of waiting for the next automatic try.
func (Retries) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	endpoint, err := model.Related[models.Webhook](&workspace, "webhooks").FromRoute(r, "webhook")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	failed, err := model.Related[models.WebhookDelivery](&endpoint, "deliveries").Where("status", "!=", models.DeliveryDelivered).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, delivery := range failed {
		if err := model.Update(r, &delivery, db.Values{"status": models.DeliveryPending}); err != nil {
			return web.Fail(err)
		}
		if _, err := queue.Dispatch(r, webhooks.DeliverWebhook{DeliveryID: delivery.ID}); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", "Retrying failed deliveries.")

	return web.Back()
}
