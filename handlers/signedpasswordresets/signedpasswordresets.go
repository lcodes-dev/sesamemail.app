package signedpasswordresets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type NewPassword struct {
	Password string `json:"password"`
}

func (f *NewPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed))
}

// Link carries a fingerprint of the password hash, so it stops working once used.
func Link(ctx context.Context, user *models.User) (string, error) {
	return urls.TemporarySignedRoute(ctx, "password-resets.edit", time.Hour, "user", user.ID, "v", fingerprint(user))
}

func Edit(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("auth/ResetPassword", inertia.Props{
		"action":  r.URL.RequestURI(),
		"email":   user.Email,
		"expired": r.URL.Query().Get("v") != fingerprint(&user),
	})
}

func Update(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if r.URL.Query().Get("v") != fingerprint(&user) {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[NewPassword]()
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

	return web.RedirectRoute("home")
}

func fingerprint(user *models.User) string {
	sum := sha256.Sum256([]byte(user.Password))

	return hex.EncodeToString(sum[:8])
}
