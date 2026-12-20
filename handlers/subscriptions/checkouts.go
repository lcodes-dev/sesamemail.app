package subscriptions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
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
	workspace, resp := billingWorkspace(r)
	if resp != nil {
		return resp
	}
	if billing.PlansSoon(r) {
		return web.Invalid("plan", "Plans aren't available yet. Your free trial carries on until they are.")
	}
	form, err := r.Validate[ChosenPlan]()
	if err != nil {
		return web.Fail(err)
	}
	subscription, err := models.SubscriptionOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	if subscription != nil && subscription.AllowsSending(r) {
		return web.Invalid("plan", "This workspace already has a subscription. Change plans below or manage it in the billing portal.")
	}

	overview, err := urls.Route(r, "dashboard.show", "workspace", &workspace)
	if err != nil {
		return web.Fail(err)
	}
	url, err := billing.Checkout(r, &workspace, models.CurrentUser(r), form.Plan, form.Interval, overview+"?checkout=done")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(url)
}

func billingWorkspace(r *web.Request) (models.Workspace, *web.Response) {
	if !billing.Enabled(r) {
		return models.Workspace{}, web.Abort(http.StatusNotFound)
	}
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageBilling(&workspace)); err != nil {
		return models.Workspace{}, web.Fail(err)
	}

	return workspace, nil
}
