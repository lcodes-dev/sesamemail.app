package subscriptions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
)

// Checkouts sends the owner to Creem to subscribe to the plan they picked.
type Checkouts struct{}

// ChosenPlan is a plan and how often it's billed.
type ChosenPlan struct {
	Plan     models.Plan     `json:"plan"`
	Interval models.Interval `json:"interval"`
}

func (f *ChosenPlan) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.In(models.PlanSend, models.PlanSendInbox, models.PlanSendMarketing, models.PlanEngage)),
		rule.Field(&f.Interval, rule.Required, rule.In(models.Monthly, models.Yearly)),
	)
}

func (Checkouts) Store(r *web.Request) *web.Response {
	if !billing.Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageBilling(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ChosenPlan]()
	if err != nil {
		return web.Fail(err)
	}

	overview, err := urls.Route(r, "dashboard.show", "workspace", workspace.Slug)
	if err != nil {
		return web.Fail(err)
	}
	url, err := billing.Checkout(r, &workspace, models.CurrentUser(r), form.Plan, form.Interval, overview)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(url)
}
