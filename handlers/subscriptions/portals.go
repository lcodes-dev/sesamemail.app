package subscriptions

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
)

// Portals sends the owner to Creem's portal to change the card, cancel or download invoices.
type Portals struct{}

func (Portals) Store(r *web.Request) *web.Response {
	workspace, resp := billingWorkspace(r)
	if resp != nil {
		return resp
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
