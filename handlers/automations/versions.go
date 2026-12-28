package automations

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/automations"
	"app/models"
)

// Versions are what an automation did over time. Publishing makes one from the draft.
type Versions struct{}

func (Versions) Store(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	reason, err := automations.Publish(r, &workspace, &automation, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	if reason != "" {
		return web.Invalid("automation", reason)
	}
	inertia.Flash(r, "toast", automation.Name+" is on.")

	return web.RedirectRoute("automations.show", "workspace", &workspace, "automation", &automation)
}
