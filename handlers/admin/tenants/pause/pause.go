package pause

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin/tenants"
	"app/models"
)

type Pause struct {
	Note string `json:"note"`
}

func (f *Pause) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Required, rule.Max(500)))
}

// Store pauses a tenant. Its mail stays accepted and is held until it's resumed.
func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.HandleTenants()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Pause]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ChangeTenantStatus(r, &workspace, models.Paused, &form.Note, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", workspace.Name+" is paused.")

	return tenants.RedirectToShow(&workspace)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.HandleTenants()); err != nil {
		return web.Fail(err)
	}

	if err := actions.ChangeTenantStatus(r, &workspace, models.Active, nil, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", workspace.Name+" is sending again.")

	return tenants.RedirectToShow(&workspace)
}
