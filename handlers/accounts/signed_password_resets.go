package accounts

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type SignedPasswordResets struct{}

type SignedPassword struct {
	Password string `json:"password"`
}

func (f *SignedPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed))
}

// Fingerprint is the password fingerprint the signed link carries.
type Fingerprint struct {
	V string `json:"v"`
}

func (SignedPasswordResets) Edit(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	link, err := r.Query[Fingerprint]()
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("auth/ResetPassword", inertia.Props{
		"action":  r.URL.RequestURI(),
		"email":   user.Email,
		"expired": link.V != user.PasswordFingerprint(),
	})
}

func (SignedPasswordResets) Update(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	link, err := r.Query[Fingerprint]()
	if err != nil {
		return web.Fail(err)
	}
	if link.V != user.PasswordFingerprint() {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[SignedPassword]()
	if err != nil {
		return web.Fail(err)
	}

	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &user, db.Values{"password": password, "remember_token": nil}); err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("overview")
}
