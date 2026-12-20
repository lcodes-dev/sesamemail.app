package public

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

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
	status, err := models.MemberStatusOf(r, &list, contact.ID)
	if err == nil && status == "" {
		err = &web.Error{Status: http.StatusNotFound}
	}

	return contact, list, status, err
}
