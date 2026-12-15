package site

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audience"
	"app/models"
)

// NewsletterSubscriptions is the newsletter form at the foot of every public page.
type NewsletterSubscriptions struct{}

type NewsletterSignUp struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *NewsletterSignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
	)
}

// Store subscribes the address. A double opt-in list holds it until the emailed link is followed, so the reply is the
// same whether or not the address was already there.
func (NewsletterSubscriptions) Store(r *web.Request) *web.Response {
	list, err := audience.Newsletter(r)
	if err != nil {
		return web.Fail(err)
	}
	if list == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[NewsletterSignUp]()
	if err != nil {
		return web.Fail(err)
	}

	consent := audience.Consent{
		Kind:      models.ConsentForm,
		IP:        new(r.IP()),
		UserAgent: models.OptionalString(r.Header.Get("User-Agent")),
		Detail:    map[string]any{"source": "website"},
	}
	if _, _, err := audience.Subscribe(r, list, audience.NewMember{Email: form.Email}, consent); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "newsletter", map[string]any{"email": form.Email, "confirm": list.DoubleOptIn})

	return web.Back()
}
