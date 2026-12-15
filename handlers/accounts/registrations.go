package accounts

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// Registrations lets people sign up on the SaaS.
type Registrations struct{}

type SignUp struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	// MarketingConsent is the optional, unticked "product news and tips" box.
	MarketingConsent bool `json:"marketing_consent"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password),
	)
}

func (Registrations) Create(r *web.Request) *web.Response {
	return inertia.Render("auth/Register")
}

func (Registrations) Store(r *web.Request) *web.Response {
	form, err := r.Validate[SignUp]()
	if err != nil {
		return web.Fail(err)
	}

	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	user := models.User{Name: form.Name, Email: form.Email, Password: password}
	if form.MarketingConsent {
		user.MarketingConsentAt = new(date.Now(r))
	}
	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}

	audit := models.Audit{ActorType: models.ActorUser, ActorID: &user.ID, Action: "user.signed_up", IP: r.IP()}
	if _, err := audit.Record(r); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	if err := sendVerification(r, &user); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("verification.notice")
}
