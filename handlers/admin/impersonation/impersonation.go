package impersonation

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/models"
)

// Store opens a tenant workspace as the tenant, until the admin leaves it.
func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.HandleTenants()); err != nil {
		return web.Fail(err)
	}
	if workspace.Mode != models.Tenant {
		return web.Abort(http.StatusNotFound)
	}

	r.Session().Put(models.ImpersonationSessionKey, workspace.ID)
	admin := models.CurrentUser(r)
	_, err = models.Audit{
		ActorType:   models.ActorPlatformAdmin,
		ActorID:     &admin.ID,
		Action:      "impersonation.started",
		WorkspaceID: &workspace.ID,
		IP:          r.IP(),
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard.show", "workspace", &workspace)
}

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

	return web.RedirectRoute("admin.tenants.show", "workspace", &workspace)
}
