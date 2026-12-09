package campaigns

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Launches struct{}

func (Launches) Store(r *web.Request) *web.Response {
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
	if campaign.Status != models.CampaignDraft {
		return web.Invalid("campaign", "This campaign has already been launched.")
	}
	if err := actions.LaunchDraft(r, &campaign); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", campaign.LaunchSummary())

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
