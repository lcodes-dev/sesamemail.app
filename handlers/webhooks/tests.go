package webhooks

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/webhooks"
)

type Tests struct{}

func (Tests) Store(r *web.Request) *web.Response {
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

	data := map[string]any{"message": "This is a test from Sesame."}
	if _, err := webhooks.Queue(r, &workspace, &endpoint, "test", nil, data); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Test sent to "+endpoint.URL+".")

	return web.RedirectRoute("webhooks.index", "workspace", &workspace)
}
