package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
)

type Cancellations struct{}

func (Cancellations) Store(r *web.Request) *web.Response {
	workspace, campaign, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	cancelled, err := actions.CancelCampaign(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	if !cancelled {
		return web.Invalid("campaign", "This campaign has already finished.")
	}
	inertia.Flash(r, "toast", "Cancelled. Nobody else will get it.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
