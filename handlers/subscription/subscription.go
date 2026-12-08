// Package subscription changes the plan: adding or removing an add-on, or switching between monthly and yearly.
package subscription

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/billing"
	"app/handlers/checkouts"
	"app/models"
)

func Update(r *web.Request) *web.Response {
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
	form, err := r.Validate[checkouts.ChosenPlan]()
	if err != nil {
		return web.Fail(err)
	}

	subscription, err := models.SubscriptionOf(r, workspace.ID)
	switch {
	case err != nil:
		return web.Fail(err)
	case subscription == nil || !subscription.AllowsSending(r):
		return web.Invalid("plan", "Choose a plan first.")
	}
	settings := web.RedirectRoute("settings.show", "workspace", workspace.Slug)
	if subscription.Plan == form.Plan && subscription.Interval == form.Interval {
		return settings
	}

	if err := billing.ChangePlan(r, subscription, form.Plan, form.Interval); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Plan changed.")

	return settings
}
