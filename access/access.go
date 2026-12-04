// Package access holds the middleware that decides who reaches which part of the app.
package access

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
)

// SetupPending hides the setup page once anybody has an account.
func SetupPending(r *web.Request, next web.Next) *web.Response {
	pending, err := actions.SetupPending(r)
	if err != nil {
		return web.Fail(err)
	}
	if !pending {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

// PlatformStaff hides the admin area from everybody but platform staff.
func PlatformStaff(r *web.Request, next web.Next) *web.Response {
	if models.CurrentUser(r).PlatformRole == nil {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

// Member lets only the workspace's members in, keeps suspended workspaces read-only, and audits every change an
// admin makes while opened as the tenant.
func Member(r *web.Request, next web.Next) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ViewWorkspace(&workspace)); err != nil {
		return web.Fail(err)
	}

	if safe(r) {
		return next(r)
	}

	if workspace.SendingStatus == models.Suspended {
		return web.Abortf(http.StatusForbidden, "This workspace is suspended, so nothing in it can be changed.")
	}

	if impersonation, ok := models.CurrentImpersonation(r); ok && impersonation.WorkspaceID == workspace.ID {
		_, err := models.Audit{
			ActorType:   models.ActorPlatformAdmin,
			ActorID:     &impersonation.AdminID,
			Action:      "impersonation.write",
			WorkspaceID: &workspace.ID,
			IP:          r.IP(),
			Summary:     map[string]any{"method": r.Method, "path": r.URL.Path},
		}.Record(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	return next(r)
}

// OpenImpersonation carries an admin's "Open as tenant" from the session into every role check the request makes.
func OpenImpersonation(r *web.Request, next web.Next) *web.Response {
	workspaceID, ok := r.Session().Value[uuid.UUID](models.ImpersonationSessionKey)
	user := models.CurrentUser(r)
	if !ok || user == nil {
		return next(r)
	}

	if impersonation, ok := models.NewImpersonation(workspaceID, user); ok {
		r = r.WithContext(impersonation.Begin(r))
	}

	return next(r)
}

func safe(r *web.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
}
