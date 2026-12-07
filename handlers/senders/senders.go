// Package senders names the addresses a verified domain sends from.
package senders

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type AddSender struct {
	identity *models.Identity

	LocalPart string `json:"local_part" transform:"lowercase"`
	ReplyTo   string `json:"reply_to"`
}

func (f *AddSender) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.LocalPart, rule.Required, rule.Max(64),
			rule.Regex("(?i)\\A[a-z0-9!#$%&'*+/=?^_`{|}~-]+(?:\\.[a-z0-9!#$%&'*+/=?^_`{|}~-]+)*\\z"),
			model.Unique[models.Sender]("local_part").Where("identity_id", f.identity.ID)).Label("address"),
		rule.Field(&f.ReplyTo, rule.Email, rule.Max(254)).Label("reply-to"),
	)
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	form := AddSender{identity: &identity}
	if err := r.ValidateInto(&form); err != nil {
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

	return web.RedirectRoute("identities.show", "workspace", &workspace, "identity", &identity)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")
	if err != nil {
		return web.Fail(err)
	}
	sender, err := model.Related[models.Sender](&identity, "senders").FromRoute(r, "sender")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", sender.LocalPart+"@"+identity.Name+" was removed.")
	if err := model.Delete(r, &sender); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("identities.show", "workspace", &workspace, "identity", &identity)
}
