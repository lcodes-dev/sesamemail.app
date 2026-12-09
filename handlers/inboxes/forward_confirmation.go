package inboxes

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// ForwardConfirmation marks an inbox's forward as confirmed.
type ForwardConfirmation struct{}

// Store is the forward confirmed, or its provider not asking: either way the next step is a test.
func (ForwardConfirmation) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	inbox, err := model.Related[models.Inbox](&workspace, "inboxes").FromRoute(r, "inbox")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &inbox, db.Values{"forward_confirmed_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}
