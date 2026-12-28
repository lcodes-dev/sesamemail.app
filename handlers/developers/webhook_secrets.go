package developers

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/webhooks"
)

// WebhookSecrets rotates an endpoint's signing secret.
type WebhookSecrets struct{}

func (WebhookSecrets) Store(r *web.Request) *web.Response {
	_, endpoint, err := webhookFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	secret, err := webhooks.Rotate(r, &endpoint)
	if err != nil {
		return web.Fail(err)
	}
	if err := auditWebhook(r, &endpoint, "webhook.secret_rotated"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "webhook_secret", secret)

	return web.Back()
}
