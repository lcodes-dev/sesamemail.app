package campaigns

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Cancellations struct{}

func (Cancellations) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	campaign, err := model.Related[models.Campaign](&workspace, "campaigns").FromRoute(r, "campaign")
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
		return web.Invalid("campaign", "This campaign has already finished.")
	}
	inertia.Flash(r, "toast", "Cancelled. Nobody else will get it.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
