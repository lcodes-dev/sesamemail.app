package discards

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
	count, err := actions.DiscardFailedRecipients(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Discarded %d.", count))

	return campaigns.RedirectToShow(&workspace, &campaign)
}
