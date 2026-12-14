package campaigns

import (
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
)

type Discards struct{}

func (Discards) Store(r *web.Request) *web.Response {
	workspace, campaign, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	count, err := actions.DiscardFailedRecipients(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Discarded %d.", count))

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
