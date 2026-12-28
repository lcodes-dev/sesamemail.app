package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Pause struct{}

func (Pause) Store(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	paused, err := actions.PauseCampaign(r, &campaign, models.CurrentUser(r))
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
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[GoAhead]()
	if err != nil {
		return web.Fail(err)
	}
	reason, err := actions.ResumeCampaign(r, &campaign, models.CurrentUser(r), form.SendAnyway)
	if err != nil {
		return web.Fail(err)
	}
	if reason != "" {
		return web.Invalid("campaign", reason)
	}
	inertia.Flash(r, "toast", "Resumed.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
