package deliverability

import (
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/campaigns"
	"app/models"
)

// Pace is how fast all of a sender's campaigns grow.
type Pace struct{}

func (Pace) Update(r *web.Request) *web.Response {
	sender, err := senderFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[actions.ChosenPace]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ChangeSenderPace(r, &sender, models.CurrentUser(r), form); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Warm-up changed for "+sender.Name+".")

	return web.Back()
}

// Recoveries win back a provider that files a sender's mail as spam or refuses it.
type Recoveries struct{}

type Recovery struct {
	Provider models.Provider `json:"provider"`
	// SkipHeld leaves everyone else out of campaigns until it's over, instead of sending them later.
	SkipHeld bool `json:"skip_held"`
}

func (f *Recovery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Provider, rule.Required, rule.In(models.Providers...)))
}

func (Recoveries) Store(r *web.Request) *web.Response {
	sender, err := senderFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Recovery]()
	if err != nil {
		return web.Fail(err)
	}
	if err := campaigns.StartRecovery(r, &sender, form.Provider, models.CurrentUser(r), form.SkipHeld); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Recovery started at "+campaigns.Named(form.Provider)+".")

	return web.Back()
}

// Destroy ends the recovery at the provider in the path early.
func (Recoveries) Destroy(r *web.Request) *web.Response {
	sender, err := senderFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	provider := models.Provider(r.PathValue("recovery"))
	if !slices.Contains(models.Providers, provider) {
		return web.Abort(http.StatusNotFound)
	}
	if err := campaigns.EndRecovery(r, &sender, provider); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Back to the usual pace at "+campaigns.Named(provider)+".")

	return web.Back()
}

func senderFromRoute(r *web.Request) (models.Identity, error) {
	workspace := access.Workspace(r)

	return model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")
}
