package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type TestSend struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *TestSend) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
	)
}

type TestSends struct{}

func (TestSends) Store(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[TestSend]()
	if err != nil {
		return web.Fail(err)
	}
	reason, err := actions.SendCampaignTest(r, &workspace, &campaign, form.Email)
	if err != nil {
		return web.Fail(err)
	}
	if reason != "" {
		return web.Invalid("email", reason)
	}
	inertia.Flash(r, "toast", "Test sent to "+form.Email+".")

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
