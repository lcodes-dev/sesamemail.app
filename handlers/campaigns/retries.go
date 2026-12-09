package campaigns

import (
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Retries struct{}

func (Retries) Store(r *web.Request) *web.Response {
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
	count, err := actions.RetryFailedRecipients(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Retrying %d.", count))

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
