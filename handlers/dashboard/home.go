package dashboard

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// Home sends a signed-in person to their first workspace, or says they have none yet.
type Home struct{}

func (Home) Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	workspace, err := models.WorkspacesOf(user).First(r)
	switch {
	case err == nil:
		return web.RedirectRoute("dashboard.show", "workspace", &workspace)
	case !db.IsNotFound(err):
		return web.Fail(err)
	case user.PlatformRole != nil && services.From(r).Sesame.SaasEnabled:
		return web.RedirectRoute("admin.overview")
	}

	return inertia.Render("NoWorkspace")
}
