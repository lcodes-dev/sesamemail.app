// Package relays answers apps that send through Mailgun's API.
package relays

import (
	"net/http"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
)

// Domain lets a request in when the domain in its address is a verified one of the workspace.
type Domain struct{}

func (Domain) Handle(r *web.Request, next web.Next) *web.Response {
	workspace := access.Workspace(r)
	verified, err := model.Related[models.Identity](&workspace, "identities").
		WhereEq("kind", models.DomainIdentity).
		WhereEq("name", domainOf(r)).
		WhereEq("status", models.IdentityVerified).
		Exists(r)
	switch {
	case err != nil:
		return web.Fail(err)
	case !verified:
		return web.Fail(&actions.SendError{
			Status:  http.StatusNotFound,
			Message: domainOf(r) + " isn't a verified domain in Sesame. Add it under Domains, or fix the domain in your app's Mailgun settings.",
		})
	}

	return next(r)
}

func domainOf(r *web.Request) string { return strings.ToLower(r.PathValue("domain")) }

func invalid(message string) error {
	return &actions.SendError{Status: http.StatusBadRequest, Code: "validation", Message: message}
}
