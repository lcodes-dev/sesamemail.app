package public

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/audience"
	"app/models"
)

type Preferences struct{}

type Choices struct {
	Lists map[string]bool `json:"lists"`
}

type choice struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Subscribed  bool      `json:"subscribed"`
}

// Show lists every list the contact has been on, so they can leave or come back to each one.
func (Preferences) Show(r *web.Request) *web.Response {
	contact, lists, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	choices := make([]choice, 0, len(lists))
	for _, list := range lists {
		choices = append(choices, choice{list.ID, list.Name, list.Description, list.Join.Status == models.MemberSubscribed})
	}

	return inertia.Render("public/Preferences", inertia.Props{"email": contact.Email, "lists": choices})
}

func (Preferences) Update(r *web.Request) *web.Response {
	contact, lists, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[Choices]()
	if err != nil {
		return web.Fail(err)
	}

	for _, list := range lists {
		wanted, ok := form.Lists[list.ID.String()]
		subscribed := list.Join.Status == models.MemberSubscribed
		switch {
		case ok && wanted && !subscribed:
			err = audience.Resubscribe(r, &list.ContactList, &contact, audience.Consent{Kind: models.ConsentForm, Attested: true})
		case ok && !wanted && subscribed:
			err = audience.Unsubscribe(r, &list.ContactList, &contact, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true})
		}
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}

func find(r *web.Request) (models.Contact, []models.ListedList, error) {
	contact, err := model.FromRoute[models.Contact](r, "contact")
	if err != nil {
		return contact, nil, err
	}
	lists, err := model.Related[models.ListedList](&contact, "lists").Get(r)

	return contact, lists, err
}
