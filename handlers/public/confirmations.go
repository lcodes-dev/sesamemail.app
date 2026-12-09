package public

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/audience"
	"app/models"
)

type Confirmations struct{}

// Show only offers a button: mail scanners open links, and that mustn't count as consent.
func (Confirmations) Show(r *web.Request) *web.Response {
	contact, list, status, err := audience.FromLink(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("public/Confirmation", inertia.Props{"list": list.Name, "email": contact.Email, "status": status})
}

func (Confirmations) Store(r *web.Request) *web.Response {
	contact, list, _, err := audience.FromLink(r)
	if err != nil {
		return web.Fail(err)
	}

	if _, err := audience.Confirm(r, &list, &contact, audience.ConsentFrom(r, models.ConsentConfirmed)); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
