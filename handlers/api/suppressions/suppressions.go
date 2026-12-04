package suppressions

import (
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	websuppressions "app/handlers/suppressions"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.ReadScope); err != nil {
		return web.Fail(err)
	}

	suppressions, err := model.Query[models.Suppression]().
		WhereEq("workspace_id", key.WorkspaceID).
		Latest("created_at").
		Latest("id").
		CursorPaginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(suppressions)
}

func Store(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.FullScope); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[websuppressions.SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	if err := models.Suppress(r, key.WorkspaceID, form.Email, models.Manual, "api", nil); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"email": form.Email})
}

func Destroy(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.FullScope); err != nil {
		return web.Fail(err)
	}

	_, err := model.Query[models.Suppression]().
		WhereEq("workspace_id", key.WorkspaceID).
		WhereEq("email", strings.ToLower(r.PathValue("email"))).
		Delete(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
