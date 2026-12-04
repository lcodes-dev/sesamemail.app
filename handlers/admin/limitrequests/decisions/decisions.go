package decisions

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewDecision struct {
	Approve bool    `json:"approve"`
	Quota   *int32  `json:"quota"`
	Note    *string `json:"note"`
}

func (f *NewDecision) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Quota, rule.Min(1)),
		rule.Field(&f.Note, rule.Max(1000)),
	)
}

func Store(r *web.Request) *web.Response {
	request, err := model.FromRoute[models.LimitRequest](r, "limit_request")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.HandleTenants()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewDecision]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.Approve && (form.Note == nil || *form.Note == "") {
		return web.Fail(actions.Invalid("note", "Say why, so the tenant knows what to change."))
	}

	decision := actions.Decision{Approve: form.Approve, Quota: request.RequestedQuota, Note: form.Note}
	if form.Quota != nil {
		decision.Quota = *form.Quota
	}
	if err := actions.DecideLimit(r, &request, models.CurrentUser(r), decision); err != nil {
		return web.Fail(err)
	}
	outcome := "denied"
	if form.Approve {
		outcome = "approved"
	}
	inertia.Flash(r, "toast", request.Reference()+" was "+outcome+".")

	return web.RedirectRoute("admin.limit-requests.index")
}
