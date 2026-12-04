package impersonation

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/handlers/admin/tenants"
	"app/models"
)

// Destroy leaves the tenant workspace the admin opened, back to its admin page.
func Destroy(r *web.Request) *web.Response {
	workspaceID, ok := r.Session().Pull[uuid.UUID](models.ImpersonationSessionKey)
	if !ok {
		return web.RedirectRoute("admin.overview")
	}

	admin := models.CurrentUser(r)
	_, err := models.Audit{
		ActorType:   models.ActorPlatformAdmin,
		ActorID:     &admin.ID,
		Action:      "impersonation.ended",
		WorkspaceID: &workspaceID,
		IP:          r.IP(),
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}

	workspace, err := model.Find[models.Workspace](r, workspaceID)
	if db.IsNotFound(err) {
		return web.RedirectRoute("admin.overview")
	} else if err != nil {
		return web.Fail(err)
	}

	return tenants.RedirectToShow(&workspace)
}
