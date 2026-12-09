package webhooks

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type SecretRotations struct{}

// Store makes a new signing secret. The old one keeps signing for a day so receivers can switch without dropping
// events.
func (SecretRotations) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := models.RotateSecret(r, workspace.ID); err != nil {
		return web.Fail(err)
	}
	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &models.CurrentUser(r).ID,
		Action:      "webhook_secret.rotated",
		WorkspaceID: &workspace.ID,
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "New signing secret. The old one keeps signing for 24 hours.")

	return web.RedirectRoute("webhooks.index", "workspace", &workspace)
}
