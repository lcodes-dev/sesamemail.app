package subscriptions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/access"
	"app/billing"
	"app/models"
)

// UnfinishedCheckout is the note about a checkout the owner left without paying.
type UnfinishedCheckout struct{}

func (UnfinishedCheckout) Destroy(r *web.Request) *web.Response {
	if !billing.Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageBilling(&workspace)); err != nil {
		return web.Fail(err)
	}
	if err := billing.ForgetCheckout(r, &workspace); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
