package public

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"uuid"

	"app/audience"
	"app/models"
)

type Unsubscribes struct{}

func (Unsubscribes) Show(r *web.Request) *web.Response {
	contact, list, status, err := leaving(r)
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
func (Unsubscribes) Store(r *web.Request) *web.Response {
	contact, list, status, err := leaving(r)
	if err != nil {
		return web.Fail(err)
	}

	if status == models.MemberUnsubscribed {
		return web.Text("")
	}
	if err := audience.Unsubscribe(r, &list, &contact, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true}); err != nil {
		return web.Fail(err)
	}

	return web.Text("")
}

// leaving is fromLink for emails that outlive their list: nobody is on a deleted one any more, and the link still works.
func leaving(r *web.Request) (models.Contact, models.ContactList, models.MemberStatus, error) {
	contact, list, status, err := fromLink(r)
	if db.IsNotFound(err) && contact.ID != uuid.Nil() {
		return contact, models.ContactList{Name: "These emails"}, models.MemberUnsubscribed, nil
	}

	return contact, list, status, err
}
