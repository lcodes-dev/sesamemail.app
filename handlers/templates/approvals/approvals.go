package approvals

import (
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/handlers/templates"
	"app/models"
)

type Approve struct {
	VersionID uuid.UUID `json:"version_id"`
}

func (f *Approve) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.VersionID, rule.Required))
}

func Store(r *web.Request) *web.Response {
	workspace, template, err := templates.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.LaunchMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Approve]()
	if err != nil {
		return web.Fail(err)
	}

	version, err := model.Related[models.TemplateVersion](&template, "versions").WhereEq("id", form.VersionID).First(r)
	if db.IsNotFound(err) {
		return web.Fail(actions.Invalid("version_id", "That version isn't one of this template's."))
	} else if err != nil {
		return web.Fail(err)
	}
	if version.HasErrors() {
		return web.Fail(actions.Invalid("version_id", "Fix the errors to approve this version."))
	}

	if err := actions.Approve(r, &template, &version, auth.User[models.User](r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("v%d approved.", version.Number))

	return templates.RedirectToShow(&workspace, &template)
}
