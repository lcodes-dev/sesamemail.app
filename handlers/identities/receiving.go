package identities

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Receiving sets up receiving email for a verified domain.
type Receiving struct{}

func (Receiving) Store(r *web.Request) *web.Response {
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
	if identity.Kind != models.DomainIdentity || identity.Receiving || identity.Status != models.IdentityVerified {
		return web.Invalid("identity", "Only a verified domain can receive email.")
	}

	if _, err := actions.Receive(r, models.CurrentUser(r), &workspace, &identity); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("identities.index", "workspace", &workspace)
}
