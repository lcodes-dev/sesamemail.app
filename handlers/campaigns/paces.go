package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/campaigns"
	"app/models"
)

// Pace is how fast a campaign grows at each provider.
type Pace struct{}

func (Pace) Update(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[actions.ChosenPace]()
	if err != nil {
		return web.Fail(err)
	}
	if campaign.IdentityID == nil {
		return web.Invalid("campaign", "This campaign's sender was deleted.")
	}
	sender, err := model.Find[models.Identity](r, *campaign.IdentityID)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ChangeCampaignPace(r, &campaign, &sender, models.CurrentUser(r), form); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Warm-up changed.")

	return web.Back()
}

// ProviderResumes send a campaign again to a provider it stopped at.
type ProviderResumes struct{}

type PickProvider struct {
	Provider models.Provider `json:"provider"`
}

func (f *PickProvider) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Provider, rule.Required, rule.In(models.Providers...)))
}

func (ProviderResumes) Store(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PickProvider]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := campaigns.ResumeProvider(r, &campaign, form.Provider); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sending to "+campaigns.Named(form.Provider)+" again.")

	return web.Back()
}
