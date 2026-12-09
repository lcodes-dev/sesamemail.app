package inboxes

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Forward records the forward someone set up in their current email.
type Forward struct{}

// Store is someone saying they set up the forward in their current email.
func (Forward) Store(r *web.Request) *web.Response {
	return change(r, db.Values{"forward_set_up_at": date.Now(r)})
}

// Destroy goes back to the first step, to change the forward.
func (Forward) Destroy(r *web.Request) *web.Response {
	return change(r, db.Values{"forward_set_up_at": nil, "forward_confirmed_at": nil, "forward_code": nil, "forward_link": nil})
}

func change(r *web.Request, values db.Values) *web.Response {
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
	if err := model.Update(r, &inbox, values); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}
