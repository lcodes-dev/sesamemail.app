package accounts

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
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

// Registrations lets people sign up on the SaaS.
type Registrations struct{}

type SignUp struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	// MarketingConsent is the optional, unticked "product news and tips" box.
	MarketingConsent bool `json:"marketing_consent"`
	// Turnstile is the token Cloudflare's widget adds to the form.
	Turnstile string `json:"cf-turnstile-response"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, models.PersonName),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password),
		rule.Field(&f.Turnstile, access.Human{}).Label("check"),
	)
}

func (Registrations) Create(r *web.Request) *web.Response {
	siteKey := ""
	if sesame := services.From(r).Sesame; sesame.TurnstileOn() {
		siteKey = sesame.TurnstileSiteKey
	}

	return inertia.Render("auth/Register", inertia.Props{"turnstile_site_key": siteKey})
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
	homeRegion := services.From(r).Sesame.AwsRegion
	if homeRegion == "" {
		homeRegion = "us-east-1"
	}

	var user models.User
	err = db.Transaction(r, func(ctx context.Context) error {
		user = models.User{Name: form.Name, Email: form.Email, Password: password}
		if form.MarketingConsent {
			user.MarketingConsentAt = new(date.Now(ctx))
		}
		if err := model.Create(ctx, &user); err != nil {
			return err
		}

		workspace, err := actions.OpenWorkspace(ctx, &user, actions.DefaultWorkspaceName, homeRegion)
		if err != nil {
			return err
		}

		audit := models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &user.ID,
			Action:      "user.signed_up",
			WorkspaceID: &workspace.ID,
		}
		_, err = audit.Record(ctx)

		return err
	})
	if err != nil {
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
