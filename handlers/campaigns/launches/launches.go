package launches

import (
	"fmt"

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
	if campaign.Status != models.CampaignDraft {
		return web.Fail(actions.Invalid("campaign", "This campaign has already been launched."))
	}
	sender, reason, err := actions.CampaignReady(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	if reason != "" {
		return web.Fail(actions.Invalid("campaign", reason))
	}

	if err := actions.LaunchCampaign(r, &campaign, &sender); err != nil {
		return web.Fail(err)
	}
	toast := fmt.Sprintf("Launched to %d recipients.", campaign.Total)
	if campaign.Status == models.CampaignScheduled {
		toast = "Scheduled."
	}
	inertia.Flash(r, "toast", toast)

	return campaigns.RedirectToShow(&workspace, &campaign)
}
