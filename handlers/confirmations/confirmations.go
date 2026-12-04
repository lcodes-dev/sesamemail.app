package confirmations

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audience"
	"app/models"
)

// Show only offers a button: mail scanners open links, and that mustn't count as consent.
func Show(r *web.Request) *web.Response {
	contact, list, status, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("public/Confirmation", inertia.Props{"list": list.Name, "email": contact.Email, "status": status})
}

func Store(r *web.Request) *web.Response {
	contact, list, _, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}

	if _, err := audience.Confirm(r, &list, &contact, ConsentFrom(r, models.ConsentConfirmed)); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Find is the contact and list the link names, with the contact's status there. A list of another workspace, or one
// the contact was never on, is a link that doesn't exist.
func Find(r *web.Request) (models.Contact, models.ContactList, models.MemberStatus, error) {
	contact, err := model.FromRoute[models.Contact](r, "contact")
	if err != nil {
		return contact, models.ContactList{}, "", err
	}
	list, err := model.FromRoute[models.ContactList](r, "contact_list")
	if err != nil {
		return contact, list, "", err
	}
	if list.WorkspaceID != contact.WorkspaceID {
		return contact, list, "", &web.Error{Status: http.StatusNotFound}
	}
	status, err := audience.MemberStatusOf(r, &list, contact.ID)
	if err == nil && status == "" {
		err = &web.Error{Status: http.StatusNotFound}
	}

	return contact, list, status, err
}

func ConsentFrom(r *web.Request, kind models.ConsentKind) audience.Consent {
	return audience.Consent{
		Kind:      kind,
		Attested:  true,
		IP:        new(r.IP()),
		UserAgent: new(r.Header.Get("User-Agent")),
	}
}
