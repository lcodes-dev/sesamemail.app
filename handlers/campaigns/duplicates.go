package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Duplicates struct{}

func (Duplicates) Store(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	copied, err := actions.DuplicateCampaign(r, &workspace, &campaign, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Duplicated as a draft.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &copied)
}
