package accounts

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Sessions struct{}

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

func (Sessions) Create(r *web.Request) *web.Response {
	pending, err := actions.SetupPending(r)
	if err != nil {
		return web.Fail(err)
	}
	if pending {
		return web.RedirectRoute("setup")
	}

	return inertia.Render("auth/Login")
}

func (Sessions) Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}

	if err := attemptLogin(r, form.Email, form.Password, form.Remember); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("overview")
}

func (Sessions) Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}

// attemptLogin logs the user in, allowing five failed tries a minute for each account and network.
func attemptLogin(r *web.Request, email, password string, remember bool) error {
	limit := rate.PerMinute(5)
	key := "login:" + strings.ToLower(email) + "|" + r.IPNetwork()

	if _, err := rate.Check(r, key, limit); err != nil {
		return err
	}

	if err := auth.Attempt(r, email, password, remember); err != nil {
		if _, invalid := errors.AsType[*web.InputError](err); invalid {
			if err := rate.Hit(r, key, limit); err != nil {
				return err
			}
		}

		return err
	}

	return rate.Clear(r, key)
}
