package overview

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Show(r *web.Request) *web.Response {
	workspaces, err := model.Query[models.Workspace]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	users, err := model.Query[models.User]().Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/Overview", inertia.Props{"workspaces": workspaces, "users": users})
}
