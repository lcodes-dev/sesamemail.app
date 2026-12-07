package suppressions

import (
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type SuppressAddress struct {
	Email string  `json:"email" transform:"lowercase"`
	Note  *string `json:"note"`
}

func (f *SuppressAddress) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Message(rule.Required, "Enter the address to suppress."), rule.Email, rule.Max(254)),
		rule.Field(&f.Note, rule.Max(500)),
	)
}

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()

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
	form, err := r.Validate[SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	if err := models.Suppress(r, key.WorkspaceID, form.Email, models.Manual, "api", models.Origin{}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"email": form.Email})
}

func Destroy(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()

	_, err := model.Query[models.Suppression]().
		WhereEq("workspace_id", key.WorkspaceID).
		WhereEq("email", strings.ToLower(r.PathValue("email"))).
		Delete(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
