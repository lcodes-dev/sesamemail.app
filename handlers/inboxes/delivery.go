package inboxes

import (
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type ChangeDelivery struct {
	Mode actions.DeliveryMode `json:"mode"`
}

func (f *ChangeDelivery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Mode, rule.Required, rule.In(actions.DeliveryDirect, actions.DeliveryForwarded, actions.DeliverySubDomain)),
	)
}

// Delivery switches how email reaches an inbox. Receiving directly covers the whole domain, so it changes every
// inbox there.
type Delivery struct{}

func (Delivery) Update(r *web.Request) *web.Response {
	workspace, inbox, domain, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ChangeDelivery]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ChangeInboxDelivery(r, models.CurrentUser(r), &workspace, &inbox, &domain, form.Mode); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}
