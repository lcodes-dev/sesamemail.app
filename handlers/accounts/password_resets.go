package accounts

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

type PasswordResets struct{}

type ForgotPassword struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

type NewPassword struct {
	Token    string `json:"token"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *NewPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
	)
}

func (PasswordResets) Create(r *web.Request) *web.Response {
	return inertia.Render("auth/ForgotPassword")
}

func (PasswordResets) Store(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPassword]()
	if err != nil {
		return web.Fail(err)
	}

	err = auth.SendResetLinkWith(r, form.Email, func(ctx context.Context, user *models.User, link string) error {
		reset := mails.ResetPassword{URL: link}
		if user.HasVerifiedEmail() {
			reset.Name = user.Name
		}

		return mail.To(user).Queue(ctx, reset)
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "If that email has an account, we've sent it a reset link.")

	return web.Back()
}

// ResetLink is the address the reset email was sent to, which the link carries.
type ResetLink struct {
	Email string `json:"email"`
}

func (PasswordResets) Edit(r *web.Request) *web.Response {
	token := r.PathValue("token")

	link, err := r.Query[ResetLink]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := auth.ValidateResetToken[models.User](r, link.Email, token)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("auth/ResetPassword", inertia.Props{
		"action":  "/reset-password",
		"token":   token,
		"email":   link.Email,
		"expired": user == nil,
	})
}

func (PasswordResets) Update(r *web.Request) *web.Response {
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("overview")
}
