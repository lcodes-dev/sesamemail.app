package public

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audience"
	"app/models"
)

// fromLink is the contact and list the link names, with the contact's status there. A list of another workspace, or one
// the contact was never on, is a link that doesn't exist.
func fromLink(r *web.Request) (models.Contact, models.ContactList, models.MemberStatus, error) {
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

// consentFrom records the subscriber's own action, with where it came from.
func consentFrom(r *web.Request, kind models.ConsentKind) audience.Consent {
	return audience.Consent{
		Kind:      kind,
		Attested:  true,
		IP:        new(r.IP()),
		UserAgent: new(r.Header.Get("User-Agent")),
	}
}
