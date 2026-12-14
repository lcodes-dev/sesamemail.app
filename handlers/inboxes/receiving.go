package inboxes

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Receiving tries setting up receiving again, after fixing what made it fail.
type Receiving struct{}

func (Receiving) Store(r *web.Request) *web.Response {
	workspace, inbox, domain, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}

	receiving := &domain
	if !domain.ReceivesDirectly {
		if receiving, err = models.SubDomainOf(r, &workspace, &domain); err != nil {
			return web.Fail(err)
		}
	}
	if receiving != nil {
		if err := actions.EnableReceiving(r, receiving); err != nil {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}
