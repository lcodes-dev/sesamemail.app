package workspaces

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
	"app/services"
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

var assignable = rule.Message(rule.In(models.Owner, models.Member), "Pick owner or member.")

func (Memberships) Store(r *web.Request) *web.Response {
	workspace, err := authorized(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Invite]()
	if err != nil {
		return web.Fail(err)
	}

	_, link, err := actions.Invite(r, &workspace, form.Email, form.Role, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Invitation sent to "+form.Email+".")
	if !services.From(r).Sesame.SaasEnabled {
		inertia.Flash(r, "invite_url", link)
	}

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

	if err := actions.ChangeMemberRole(r, &workspace, membership.ID, form.Role); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("settings.show", "workspace", &workspace)
}

func (Memberships) Destroy(r *web.Request) *web.Response {
	workspace, membership, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if membership.UserID == models.CurrentUser(r).ID {
		return web.Abortf(http.StatusForbidden, "You can't remove yourself from the workspace.")
	}

	if err := actions.RemoveMember(r, &workspace, membership.ID); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Removed from the team.")

	return web.RedirectRoute("settings.show", "workspace", &workspace)
}

func authorized(r *web.Request) (models.Workspace, error) {
	workspace := access.Workspace(r)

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
