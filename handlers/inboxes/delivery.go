package inboxes

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Mode is how email reaches an inbox.
type Mode string

const (
	// Direct is the domain's own MX pointing at SES.
	Direct Mode = "direct"
	// Forwarded is the customer's current email forwarding the address to the in. sub-domain.
	Forwarded Mode = "forward"
	// SubDomain is people writing to the in. address itself.
	SubDomain Mode = "subdomain"
)

type ChangeDelivery struct {
	Mode Mode `json:"mode"`
}

func (f *ChangeDelivery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Mode, rule.Required, rule.In(Direct, Forwarded, SubDomain)))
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

	switch {
	case form.Mode == Direct && !domain.ReceivesDirectly:
		if refused, err := receiveDirectly(r, &domain, "mode"); refused != nil {
			return refused
		} else if err != nil {
			return web.Fail(err)
		}
	case form.Mode != Direct:
		if domain.ReceivesDirectly {
			if err := actions.StopReceivingDirectly(r, &domain); err != nil {
				return web.Fail(err)
			}
		}
		if _, err := actions.Receive(r, models.CurrentUser(r), &workspace, &domain); err != nil {
			return web.Fail(err)
		}
	}

	if forwarded := form.Mode == Forwarded; inbox.Forwarded != forwarded {
		err := model.Update(r, &inbox, db.Values{
			"forwarded":            forwarded,
			"forward_set_up_at":    nil,
			"forward_confirmed_at": nil,
			"forward_code":         nil,
			"forward_link":         nil,
		})
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}
