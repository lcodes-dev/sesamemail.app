package subscriptions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
)

// Portals sends the owner to Creem's portal to change the card, cancel or download invoices.
type Portals struct{}

func (Portals) Store(r *web.Request) *web.Response {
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
	subscription, err := models.SubscriptionOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	if subscription == nil || subscription.CreemCustomerID == nil {
		return web.Abort(http.StatusNotFound)
	}

	url, err := billing.Portal(r, *subscription.CreemCustomerID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(url)
}
