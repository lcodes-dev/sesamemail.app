package accounts

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Setup struct{}

type CompleteSetup struct {
	Name      string `json:"name"`
	Email     string `json:"email" transform:"lowercase"`
	Password  string `json:"password"`
	Workspace string `json:"workspace"`
}

func (f *CompleteSetup) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
		rule.Field(&f.Workspace, rule.Max(80)),
	)
}

func (Setup) Create(r *web.Request) *web.Response {
	return inertia.Render("Setup")
}

func (Setup) Store(r *web.Request) *web.Response {
	form, err := r.Validate[CompleteSetup]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := actions.CompleteSetup(r, actions.FirstAdmin{
		Name:      form.Name,
		Email:     form.Email,
		Password:  form.Password,
		Workspace: form.Workspace,
	})
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("overview")
}
