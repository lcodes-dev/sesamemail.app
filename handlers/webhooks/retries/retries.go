package retries

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/handlers/webhooks"
	"app/models"
	sending "app/webhooks"
)

// Store sends an endpoint's failed deliveries again now, instead of waiting for the next automatic try.
func Store(r *web.Request) *web.Response {
	workspace, endpoint, err := webhooks.Find(r)
	if err != nil {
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
		if _, err := queue.Dispatch(r, sending.DeliverWebhook{DeliveryID: delivery.ID}); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", "Retrying failed deliveries.")

	return webhooks.RedirectToIndex(&workspace)
}
