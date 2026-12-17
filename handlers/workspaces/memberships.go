package workspaces

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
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

	err = withLockedMembership(r, &workspace, membership.ID, func(ctx context.Context, current *models.Membership) error {
		if form.Role != models.Owner {
			last, err := isLastActiveOwner(ctx, &workspace, current)
			if err != nil {
				return err
			}
			if last {
				return actions.Invalid("role", "The workspace needs at least one owner.")
			}
		}

		return model.Update(ctx, current, db.Values{"role": form.Role})
	})
	if err != nil {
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

	err = withLockedMembership(r, &workspace, membership.ID, func(ctx context.Context, current *models.Membership) error {
		last, err := isLastActiveOwner(ctx, &workspace, current)
		if err != nil {
			return err
		}
		if last {
			return auth.Deny("The last owner can't be removed.")
		}

		return model.Delete(ctx, current)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Removed from the team.")

	return web.RedirectRoute("settings.show", "workspace", &workspace)
}

func withLockedMembership(r *web.Request, workspace *models.Workspace, membershipID any, fn func(context.Context, *models.Membership) error) error {
	return db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Workspace]().WhereEq("id", workspace.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		current, err := model.Find[models.Membership](ctx, membershipID)
		if err != nil {
			return err
		}

		return fn(ctx, &current)
	})
}

func isLastActiveOwner(ctx context.Context, workspace *models.Workspace, membership *models.Membership) (bool, error) {
	if membership.Role != models.Owner || membership.Status != models.MembershipActive {
		return false, nil
	}
	owners, err := model.Query[models.Membership]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("role", models.Owner).
		WhereEq("status", models.MembershipActive).
		Count(ctx)

	return owners <= 1, err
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
