// Package resends sends a pending email address a fresh verification link.
package resends

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/identities"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	workspace, identity, err := identities.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	if identity.Kind != models.EmailIdentity || identity.Status == models.IdentityVerified {
		return web.Abort(http.StatusNotFound)
	}

	if err := actions.ResendVerification(r, &identity); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "AWS sent a new verification email to "+identity.Name+".")

	return identities.RedirectToShow(&workspace, &identity)
}
