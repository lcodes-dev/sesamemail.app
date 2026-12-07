// Package checkouts sends the owner to Creem to subscribe.
package checkouts

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	if !billing.Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageBilling(&workspace)); err != nil {
		return web.Fail(err)
	}

	overview, err := urls.Route(r, "dashboard.show", "workspace", workspace.Slug)
	if err != nil {
		return web.Fail(err)
	}
	url, err := billing.Checkout(r, &workspace, models.CurrentUser(r), overview)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(url)
}
