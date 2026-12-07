package cancellations

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/campaigns"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	workspace, campaign, err := campaigns.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	cancelled, err := actions.CancelCampaign(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	if !cancelled {
		return web.Fail(actions.Invalid("campaign", "This campaign has already finished."))
	}
	inertia.Flash(r, "toast", "Cancelled. Nobody else will get it.")

	return campaigns.RedirectToShow(&workspace, &campaign)
}
