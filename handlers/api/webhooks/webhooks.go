// Package webhooks manages a workspace's webhook endpoints over the API.
package webhooks

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/models"
	"app/webhooks"
)

func Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	endpoints, err := model.Related[models.WebhookEndpoint](&workspace, "webhook_endpoints").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": endpoints})
}

type created struct {
	models.WebhookEndpoint
	Secret string `json:"secret"`
}

// Store is the only answer that carries the signing secret.
func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[webhooks.Endpoint]()
	if err != nil {
		return web.Fail(err)
	}
	endpoint, err := webhooks.Add(r, workspace.ID, nil, form)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(created{endpoint, endpoint.Secret.Value}).WithStatus(http.StatusCreated)
}

func Show(r *web.Request) *web.Response {
	endpoint, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(endpoint)
}

func Update(r *web.Request) *web.Response {
	endpoint, err := find(r)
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

	return web.JSON(endpoint)
}

func Destroy(r *web.Request) *web.Response {
	endpoint, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := webhooks.Remove(r, &endpoint); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func find(r *web.Request) (models.WebhookEndpoint, error) {
	workspace := access.Workspace(r)

	return model.Related[models.WebhookEndpoint](&workspace, "webhook_endpoints").FromRoute(r, "webhook")
}
