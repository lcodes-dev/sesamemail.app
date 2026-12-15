package accounts

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audience"
	"app/models"
)

// EmailPreferences is which optional emails the signed-in user gets from Sesame itself. Account emails always go.
type EmailPreferences struct{}

type EmailChoices struct {
	ProductNews bool `json:"product_news"`
}

func (EmailPreferences) Update(r *web.Request) *web.Response {
	form, err := r.Bind[EmailChoices]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if form.ProductNews == (user.MarketingConsentAt != nil) {
		return web.Back()
	}

	var consentAt *time.Time
	kind := models.ConsentUnsubscribed
	if form.ProductNews {
		consentAt, kind = new(date.Now(r)), models.ConsentForm
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, user, db.Values{"marketing_consent_at": consentAt}); err != nil {
			return err
		}

		return audience.FollowConsent(ctx, user, newsConsent(r, kind, "settings"))
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Email preferences saved")

	return web.Back()
}

// newsConsent is the consent record for a user's own product-news choice, made in the app.
func newsConsent(r *web.Request, kind models.ConsentKind, source string) audience.Consent {
	return audience.Consent{
		Kind:      kind,
		IP:        new(r.IP()),
		UserAgent: models.OptionalString(r.Header.Get("User-Agent")),
		Detail:    map[string]any{"source": source},
	}
}
