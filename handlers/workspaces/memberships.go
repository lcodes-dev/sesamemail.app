package workspaces

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Memberships invites teammates, changes their roles and removes them.
type Memberships struct{}

type Invite struct {
	Email string      `json:"email" transform:"lowercase"`
	Role  models.Role `json:"role"`
}

func (f *Invite) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Role, rule.Required, assignable),
	)
}

type ChangeRole struct {
	Role models.Role `json:"role"`
}

func (f *ChangeRole) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required, assignable))
}

// The owner comes with the workspace, and viewers are support staff looking in.
var assignable = rule.Message(rule.In(models.Admin, models.Developer, models.CampaignManager), "Pick admin, developer or campaign manager.")

func (Memberships) Store(r *web.Request) *web.Response {
	workspace, err := authorized(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Invite]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.Invite(r, &workspace, form.Email, form.Role, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Invitation sent to "+form.Email+".")

	return web.RedirectRoute("settings.show", "workspace", &workspace)
}

func (Memberships) Update(r *web.Request) *web.Response {
	workspace, membership, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ChangeRole]()
	if err != nil {
		return web.Fail(err)
	}
	if membership.Role == models.Owner {
		return web.Invalid("role", "The owner's role can't change.")
	}

	if err := model.Update(r, &membership, db.Values{"role": form.Role}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("settings.show", "workspace", &workspace)
}

func (Memberships) Destroy(r *web.Request) *web.Response {
	workspace, membership, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if membership.Role == models.Owner {
		return web.Abortf(http.StatusForbidden, "The owner can't be removed.")
	}

	if err := model.Delete(r, &membership); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Removed from the team.")

	return web.RedirectRoute("settings.show", "workspace", &workspace)
}

func authorized(r *web.Request) (models.Workspace, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, err
	}

	return workspace, auth.Authorize(r, models.ManageTeam(&workspace))
}

func find(r *web.Request) (models.Workspace, models.Membership, error) {
	workspace, err := authorized(r)
	if err != nil {
		return workspace, models.Membership{}, err
	}
	membership, err := model.Related[models.Membership](&workspace, "memberships").FromRoute(r, "membership")

	return workspace, membership, err
}
