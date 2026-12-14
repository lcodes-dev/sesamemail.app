package accounts

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Invitations struct{}

type NewAccount struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (f *NewAccount) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password),
	)
}

type ExistingAccount struct {
	Password string `json:"password"`
}

func (f *ExistingAccount) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required))
}

func (Invitations) Show(r *web.Request) *web.Response {
	token := r.PathValue("token")

	membership, err := models.InvitedByToken(r, token)
	if err != nil {
		return web.Fail(err)
	}

	var inviter *string
	if membership.InvitedBy != nil {
		user, err := model.Find[models.User](r, *membership.InvitedBy)
		switch {
		case err == nil:
			inviter = &user.Name
		case !db.IsNotFound(err):
			return web.Fail(err)
		}
	}
	var expiresAt *time.Time
	if membership.InvitedAt != nil {
		at := membership.InvitedAt.Add(models.InvitationLifetime)
		expiresAt = &at
	}

	return inertia.Render("Invitation", inertia.Props{
		"token":       token,
		"workspace":   membership.Workspace.Name,
		"email":       membership.User.Email,
		"role":        membership.Role,
		"inviter":     inviter,
		"expires_at":  expiresAt,
		"new_account": membership.User.EmailVerifiedAt == nil,
	})
}

func (Invitations) Store(r *web.Request) *web.Response {
	membership, err := models.InvitedByToken(r, r.PathValue("token"))
	if err != nil {
		return web.Fail(err)
	}
	user := membership.User

	if user.EmailVerifiedAt == nil {
		if err := acceptNewAccount(r, &membership, user); err != nil {
			return web.Fail(err)
		}
	} else {
		if err := logIn(r, user); err != nil {
			return web.Fail(err)
		}
		if err := actions.AcceptInvitation(r, &membership, r.IP()); err != nil {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("dashboard.show", "workspace", membership.Workspace)
}

func acceptNewAccount(r *web.Request, membership *models.Membership, user *models.User) error {
	form, err := r.Validate[NewAccount]()
	if err != nil {
		return err
	}
	password, err := hash.Make(r, form.Password)
	if err != nil {
		return err
	}
	ip := r.IP()
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, user, db.Values{"name": form.Name, "password": password, "email_verified_at": date.Now(ctx)}); err != nil {
			return err
		}

		return actions.AcceptInvitation(ctx, membership, ip)
	})
	if err != nil {
		return err
	}

	return auth.Login(r, user, false)
}

func logIn(r *web.Request, user *models.User) error {
	form, err := r.Validate[ExistingAccount]()
	if err != nil {
		return err
	}

	return attemptLogin(r, user.Email, form.Password, false)
}
