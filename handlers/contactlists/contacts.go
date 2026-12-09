package contactlists

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audience"
	"app/models"
)

type Contacts struct{}

type AddContact struct {
	Email    string `json:"email" transform:"lowercase"`
	Name     string `json:"name"`
	Attested bool   `json:"attested"`
}

func (f *AddContact) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Name, rule.Max(255)),
	)
}

func (Contacts) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	list, err := model.Related[models.ContactList](&workspace, "contact_lists").FromRoute(r, "contact_list")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[AddContact]()
	if err != nil {
		return web.Fail(err)
	}

	member := audience.NewMember{Email: form.Email, Name: form.Name}
	contact, status, err := audience.Subscribe(r, &list, member, audience.Consent{Kind: models.ConsentAdmin, Attested: form.Attested})
	if err != nil {
		return web.Fail(err)
	}
	if status == models.MemberPending {
		inertia.Flash(r, "toast", contact.Email+" was asked to confirm.")
	} else {
		inertia.Flash(r, "toast", contact.Email+" is subscribed.")
	}

	return web.RedirectRoute("contact-lists.show", "workspace", &workspace, "contact_list", &list)
}

func (Contacts) Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	list, err := model.Related[models.ContactList](&workspace, "contact_lists").FromRoute(r, "contact_list")
	if err != nil {
		return web.Fail(err)
	}
	contact, err := model.Related[models.Contact](&list, "contacts").FromRoute(r, "contact")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}

	if _, err := model.Detach(r, &list, "contacts", contact.ID); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", contact.Email+" is off the list.")

	return web.RedirectRoute("contact-lists.show", "workspace", &workspace, "contact_list", &list)
}
