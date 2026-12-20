package subscriptions

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
)

// Plan changes the plan: adding or removing an add-on, or switching between monthly and yearly.
type Plan struct{}

func (Plan) Update(r *web.Request) *web.Response {
	workspace, resp := billingWorkspace(r)
	if resp != nil {
		return resp
	}
	form, err := r.Validate[ChosenPlan]()
	if err != nil {
		return web.Fail(err)
	}

	subscription, err := models.SubscriptionOf(r, workspace.ID)
	switch {
	case err != nil:
		return web.Fail(err)
	case subscription == nil || !subscription.AllowsSending(r):
		return web.Invalid("plan", "Choose a plan first.")
	case subscription.Status.IsLate():
		return web.Invalid("plan", "Plan changes wait until the late payment goes through. Update your card in Creem first.")
	}
	if subscription.Plan == form.Plan && subscription.Interval == form.Interval {
		return web.Back()
	}

	if err := billing.ChangePlan(r, subscription, form.Plan, form.Interval); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Plan changed.")

	return web.Back()
}
