package launches

import (
	"go.laravel.com/auth"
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
	if campaign.Status != models.CampaignDraft {
		return web.Fail(actions.Invalid("campaign", "This campaign has already been launched."))
	}
	if err := campaigns.Launch(r, &campaign); err != nil {
		return web.Fail(err)
	}

	return campaigns.RedirectToShow(&workspace, &campaign)
}
