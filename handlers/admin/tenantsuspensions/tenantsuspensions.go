package tenantsuspensions

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Suspension struct {
	Note string `json:"note"`
}

func (f *Suspension) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Required, rule.Max(500)))
}

// Store suspends a tenant: the API refuses its sends and its pages turn read-only.
func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperatePlatform()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Suspension]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ChangeTenantStatus(r, &workspace, models.Suspended, &form.Note, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", workspace.Name+" is suspended.")

	return web.RedirectRoute("admin.tenants.show", "workspace", &workspace)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperatePlatform()); err != nil {
		return web.Fail(err)
	}

	if err := actions.ChangeTenantStatus(r, &workspace, models.Active, nil, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", workspace.Name+" is no longer suspended.")

	return web.RedirectRoute("admin.tenants.show", "workspace", &workspace)
}
