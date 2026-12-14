package identities

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Resends sends a pending email address a fresh verification link.
type Resends struct{}

func (Resends) Store(r *web.Request) *web.Response {
	workspace, identity, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if identity.Kind != models.EmailIdentity || identity.Status == models.IdentityVerified {
		return web.Abort(http.StatusNotFound)
	}

	if err := actions.ResendVerification(r, &identity); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "AWS sent a new verification email to "+identity.Name+".")

	return web.RedirectRoute("identities.show", "workspace", &workspace, "identity", &identity)
}
