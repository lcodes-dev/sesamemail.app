package automations

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/automations"
	"app/models"
)

type Pause struct{}

// Store keeps everybody where they are and takes nobody new.
func (Pause) Store(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if automation.Status != models.AutomationActive {
		return web.Invalid("automation", "It isn't on.")
	}
	if err := model.Update(r, &automation, db.Values{"status": models.AutomationPaused}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Paused. Everyone in it stays where they are.")

	return web.RedirectRoute("automations.show", "workspace", &workspace, "automation", &automation)
}

func (Pause) Destroy(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if automation.Status != models.AutomationPaused {
		return web.Invalid("automation", "It isn't paused.")
	}
	if err := model.Update(r, &automation, db.Values{"status": models.AutomationActive, "problem": nil}); err != nil {
		return web.Fail(err)
	}
	if err := automations.Resume(r, automation.ID); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", automation.Name+" is on again.")

	return web.RedirectRoute("automations.show", "workspace", &workspace, "automation", &automation)
}
