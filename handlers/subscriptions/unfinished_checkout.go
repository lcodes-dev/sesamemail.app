package subscriptions

import (
	"go.laravel.com/web"

	"app/billing"
)

// UnfinishedCheckout is the note about a checkout the owner left without paying.
type UnfinishedCheckout struct{}

func (UnfinishedCheckout) Destroy(r *web.Request) *web.Response {
	workspace, resp := billingWorkspace(r)
	if resp != nil {
		return resp
	}
	if err := billing.ForgetCheckout(r, &workspace); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
