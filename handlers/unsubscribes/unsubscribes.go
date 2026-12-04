package unsubscribes

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/audience"
	"app/handlers/confirmations"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	contact, list, status, err := confirmations.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	preferences, err := audience.PreferencesURL(r, &contact)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("public/Unsubscribe", inertia.Props{
		"list":            list.Name,
		"email":           contact.Email,
		"status":          status,
		"preferences_url": preferences,
	})
}

// Store is RFC 8058 one-click: mailbox providers post here without a session, so it answers 200 however often it's
// called.
func Store(r *web.Request) *web.Response {
	contact, list, _, err := confirmations.Find(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := audience.Unsubscribe(r, &list, &contact, confirmations.ConsentFrom(r, models.ConsentUnsubscribed)); err != nil {
		return web.Fail(err)
	}

	return web.Text("")
}
