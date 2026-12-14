package campaigns

import (
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
)

type Retries struct{}

func (Retries) Store(r *web.Request) *web.Response {
	workspace, campaign, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	count, err := actions.RetryFailedRecipients(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Retrying %d.", count))

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
