package contacts

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/audience"
	"app/models"
)

type UpsertContact struct {
	Email      string         `json:"email" transform:"lowercase"`
	Name       string         `json:"name"`
	Attributes map[string]any `json:"attributes"`
	Consent    map[string]any `json:"consent"`
}

func (f *UpsertContact) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Name, rule.Max(255)),
	)
}

func Store(r *web.Request) *web.Response {
	_, list, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[UpsertContact]()
	if err != nil {
		return web.Fail(err)
	}

	consent := audience.Consent{Kind: models.ConsentAPI}
	if form.Consent != nil {
		consent.Attested = form.Consent["attested"] == true
		consent.IP = text(form.Consent, "ip")
		consent.UserAgent = text(form.Consent, "user_agent")
		consent.Detail = form.Consent
	}
	member := audience.NewMember{Email: form.Email, Name: form.Name, Attributes: form.Attributes}
	contact, status, err := audience.Subscribe(r, &list, member, consent)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"contact": contact, "status": status})
}

func Destroy(r *web.Request) *web.Response {
	key, list, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	contact, err := model.Query[models.Contact]().
		WhereEq("workspace_id", key.WorkspaceID).
		WhereEq("email", strings.ToLower(r.PathValue("email"))).
		First(r)
	if err == nil {
		_, err = model.Detach(r, &list, "contacts", contact.ID)
	}
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}

	return web.NoContent()
}

// find is the key and the list of its workspace that the route names, once the key may write.
func find(r *web.Request) (*models.ApiKey, models.ContactList, error) {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.FullScope); err != nil {
		return key, models.ContactList{}, err
	}
	list, err := model.FromRoute[models.ContactList](r, "contact_list")
	if err == nil && list.WorkspaceID != key.WorkspaceID {
		err = &web.Error{Status: http.StatusNotFound}
	}

	return key, list, err
}

func text(consent map[string]any, key string) *string {
	if value, ok := consent[key].(string); ok {
		return &value
	}

	return nil
}
