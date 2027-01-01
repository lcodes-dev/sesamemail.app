package identities

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type TestSends struct{}

func (TestSends) Store(r *web.Request) *web.Response {
	workspace, identity, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	subject := "Test from " + identity.Name + " via Sesame"
	text := "This test was sent from " + identity.Name + " in " + identity.Region + "."
	reason, err := actions.SendTestEmail(r, &workspace, &identity, "", user.Email, subject, nil, &text)
	if err != nil {
		return web.Fail(err)
	}

	toast := "Test sent to " + user.Email + "."
	if reason != "" {
		toast = "The test wasn't sent: " + reason
	}
	inertia.Flash(r, "toast", toast)

	return web.RedirectRoute("identities.show", "workspace", &workspace, "identity", &identity)
}
