package templates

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
	"app/models"
)

type Approvals struct{}

type Approve struct {
	VersionID uuid.UUID `json:"version_id"`
}

func (f *Approve) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.VersionID, rule.Required))
}

func (Approvals) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Approve]()
	if err != nil {
		return web.Fail(err)
	}

	version, err := model.Related[models.TemplateVersion](&template, "versions").WhereEq("id", form.VersionID).First(r)
	if db.IsNotFound(err) {
		return web.Invalid("version_id", "That version isn't one of this template's.")
	} else if err != nil {
		return web.Fail(err)
	}
	if version.HasErrors() {
		return web.Invalid("version_id", "Fix the errors to approve this version.")
	}

	if err := actions.Approve(r, &template, &version, auth.User[models.User](r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("v%d approved.", version.Number))

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}
