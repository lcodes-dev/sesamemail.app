package workspaces

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type SendingPause struct{}

// Destroy resumes sending a guardrail paused, once an owner or admin has looked into why.
func (SendingPause) Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &workspace, db.Values{"sending_status": models.Active, "status_note": nil}); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      "workspace.resumed",
		WorkspaceID: &workspace.ID,
		IP:          r.IP(),
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sending resumed.")

	return web.RedirectRoute("dashboard.show", "workspace", &workspace)
}
