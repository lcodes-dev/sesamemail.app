package campaigns

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Pause struct{}

func (Pause) Store(r *web.Request) *web.Response {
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
	paused, err := actions.PauseCampaign(r, &campaign, auth.User[models.User](r))
	if err != nil {
		return web.Fail(err)
	}
	if !paused {
		return web.Invalid("campaign", "Only a scheduled or sending campaign can be paused.")
	}
	inertia.Flash(r, "toast", "Paused.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}

func (Pause) Destroy(r *web.Request) *web.Response {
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
	reason, err := actions.ResumeCampaign(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	if reason != "" {
		return web.Invalid("campaign", reason)
	}
	inertia.Flash(r, "toast", "Resumed.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
