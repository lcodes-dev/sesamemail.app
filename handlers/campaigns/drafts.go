package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Drafts struct{}

func (Drafts) Update(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var form NewCampaign
	if err := validateCampaign(r, &form, &workspace); err != nil {
		return web.Fail(err)
	}
	if err := actions.UpdateCampaignDraft(r, &workspace, &campaign, models.CurrentUser(r), actions.NewCampaign(form)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Campaign updated.")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
