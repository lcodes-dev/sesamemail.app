package identities

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// Senders names the addresses a verified domain sends from.
type Senders struct{}

type NewSender struct {
	LocalPart string `json:"local_part" transform:"lowercase"`
	ReplyTo   string `json:"reply_to"`
}

func (Senders) Store(r *web.Request) *web.Response {
	workspace, identity, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var form NewSender
	err = r.ValidateInto(&form,
		rule.Field(&form.LocalPart, rule.Required, rule.Max(64),
			rule.Regex("(?i)\\A[a-z0-9!#$%&'*+/=?^_`{|}~-]+(?:\\.[a-z0-9!#$%&'*+/=?^_`{|}~-]+)*\\z"),
			model.Unique[models.Sender]("local_part").Where("identity_id", identity.ID)).Label("address"),
		rule.Field(&form.ReplyTo, rule.Email, rule.Max(254)).Label("reply-to"),
	)
	if err != nil {
		return web.Fail(err)
	}
	if identity.Kind != models.DomainIdentity {
		return web.Abort(http.StatusNotFound)
	}

	sender := models.Sender{WorkspaceID: workspace.ID, IdentityID: identity.ID, LocalPart: form.LocalPart}
	if form.ReplyTo != "" {
		sender.ReplyTo = &form.ReplyTo
	}
	if err := model.Create(r, &sender); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func (Senders) Destroy(r *web.Request) *web.Response {
	_, identity, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	sender, err := model.Related[models.Sender](&identity, "senders").FromRoute(r, "sender")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &sender); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", sender.LocalPart+"@"+identity.Name+" was removed.")

	return web.Back()
}
