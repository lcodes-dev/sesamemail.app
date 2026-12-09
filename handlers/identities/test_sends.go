package identities

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type TestSends struct{}

func (TestSends) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	from := identity.Name
	if identity.Kind == models.DomainIdentity {
		from = "test@" + identity.Name
	}
	text := "This test was sent from " + identity.Name + " in " + identity.Region + "."
	outgoing := actions.Outgoing{
		Payload: models.Payload{
			From:    from,
			To:      []string{user.Email},
			Subject: "Test from " + identity.Name + " via Sesame",
			Text:    &text,
		},
		Region: identity.Region,
	}

	toast := "Test sent to " + user.Email + "."
	if _, _, err := actions.Admit(r, &workspace, actions.TestSend, outgoing, ""); err != nil {
		refused, ok := errors.AsType[*actions.SendError](err)
		if !ok {
			return web.Fail(err)
		}
		toast = "The test wasn't sent: " + refused.Message
	}
	inertia.Flash(r, "toast", toast)

	return web.RedirectRoute("identities.show", "workspace", &workspace, "identity", &identity)
}
