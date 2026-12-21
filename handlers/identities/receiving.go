package identities

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Receiving sets up receiving email for a verified domain.
type Receiving struct{}

func (Receiving) Store(r *web.Request) *web.Response {
	workspace, identity, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if identity.Kind != models.DomainIdentity || identity.Receiving || identity.Status != models.IdentityVerified {
		return web.Invalid("identity", "Only a verified domain can receive email.")
	}
	if models.IsReceivingSubDomain(identity.Name) {
		return web.Invalid("identity", identity.Name+" is already an in. sub-domain. Set up receiving on "+identity.Name[3:]+" instead.")
	}

	if _, err := actions.Receive(r, models.CurrentUser(r), &workspace, &identity, "identity"); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("identities.index", "workspace", &workspace)
}

func (Receiving) Destroy(r *web.Request) *web.Response {
	workspace, identity, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.StopReceiving(r, models.CurrentUser(r), &identity); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", identity.Name+" no longer receives email.")

	return web.RedirectRoute("identities.index", "workspace", &workspace)
}
