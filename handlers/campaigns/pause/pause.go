package pause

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
	if err := auth.Authorize(r, models.LaunchMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	paused, err := actions.PauseCampaign(r, &campaign, auth.User[models.User](r))
	if err != nil {
		return web.Fail(err)
	}
	if !paused {
		return web.Fail(actions.Invalid("campaign", "Only a scheduled or sending campaign can be paused."))
	}
	inertia.Flash(r, "toast", "Paused.")

	return campaigns.RedirectToShow(&workspace, &campaign)
}

func Destroy(r *web.Request) *web.Response {
	workspace, campaign, err := campaigns.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.LaunchMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	reason, err := actions.ResumeCampaign(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	if reason != "" {
		return web.Fail(actions.Invalid("campaign", reason))
	}
	inertia.Flash(r, "toast", "Resumed.")

	return campaigns.RedirectToShow(&workspace, &campaign)
}
