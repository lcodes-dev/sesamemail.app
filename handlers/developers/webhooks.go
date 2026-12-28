package developers

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/events"
	"app/models"
	"app/webhooks"
)

// Webhooks are the addresses of the customer's own systems that hear about the workspace's activity.
type Webhooks struct{}

func (Webhooks) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[webhooks.Endpoint]()
	if err != nil {
		return web.Fail(err)
	}
	endpoint, err := webhooks.Add(r, workspace.ID, &models.CurrentUser(r).ID, form)
	if err != nil {
		return web.Fail(err)
	}
	if err := auditWebhook(r, &endpoint, "webhook.created"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "webhook_secret", endpoint.Secret.Value)

	return web.RedirectRoute("webhooks.show", "workspace", &workspace, "webhook", &endpoint)
}

func (Webhooks) Show(r *web.Request) *web.Response {
	_, endpoint, err := webhookFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("developers/Webhook", inertia.Props{
		"endpoint": endpoint,
		"types":    events.Types,
		"deliveries": inertia.Scroll(func(ctx context.Context) (any, error) {
			return model.Related[models.WebhookDelivery](&endpoint, "deliveries").
				OrderByDesc("created_at").OrderByDesc("id").Paginate(ctx, r.Page(25))
		}),
	})
}

func (Webhooks) Update(r *web.Request) *web.Response {
	workspace, endpoint, err := webhookFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[webhooks.Endpoint]()
	if err != nil {
		return web.Fail(err)
	}
	if err := webhooks.Change(r, &endpoint, form); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Saved.")

	return web.RedirectRoute("webhooks.show", "workspace", &workspace, "webhook", &endpoint)
}

func (Webhooks) Destroy(r *web.Request) *web.Response {
	workspace, endpoint, err := webhookFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := webhooks.Remove(r, &endpoint); err != nil {
		return web.Fail(err)
	}
	if err := auditWebhook(r, &endpoint, "webhook.deleted"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "The endpoint was removed.")

	return web.RedirectRoute("developers.show", "workspace", &workspace)
}

func webhookFromRoute(r *web.Request) (models.Workspace, models.WebhookEndpoint, error) {
	workspace := access.Workspace(r)
	endpoint, err := model.Related[models.WebhookEndpoint](&workspace, "webhook_endpoints").FromRoute(r, "webhook")

	return workspace, endpoint, err
}

func auditWebhook(r *web.Request, endpoint *models.WebhookEndpoint, action string) error {
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &models.CurrentUser(r).ID,
		Action:      action,
		WorkspaceID: &endpoint.WorkspaceID,
		TargetType:  "webhook_endpoint",
		TargetID:    endpoint.ID.String(),
		Summary:     map[string]any{"url": endpoint.URL},
	}.Record(r)

	return err
}
