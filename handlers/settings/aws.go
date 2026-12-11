package settings

import (
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/aws/onboarding"
	"app/models"
	"app/services"
)

// sendingIdentity is an address or domain, for the regions it sends from.
type sendingIdentity struct {
	ID     uuid.UUID             `json:"id"`
	Name   string                `json:"name"`
	Kind   models.IdentityKind   `json:"kind"`
	Region string                `json:"region"`
	Status models.IdentityStatus `json:"status"`
}

// AWS shows the details of a workspace's AWS connection and what each of its regions can do.
type AWS struct{}

func (AWS) Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	regions := []models.ConnectionRegion{}
	var externalID *string
	if connection != nil {
		if connection.ExternalID != nil {
			externalID = &connection.ExternalID.Value
		}
		if regions, err = connection.SortedRegions(r); err != nil {
			return web.Fail(err)
		}
	}

	setup, err := onboarding.OfServer(r)
	if err != nil {
		return web.Fail(err)
	}
	var updatePermissionsURL *string
	if setup != nil && connection != nil {
		if url := setup.UpdatePermissionsURL(connection); url != "" {
			updatePermissionsURL = &url
		}
	}
	available := []string{}
	for _, offered := range services.From(r).Sesame.OfferedRegions() {
		if !slices.ContainsFunc(regions, func(region models.ConnectionRegion) bool { return region.Region == offered }) {
			available = append(available, offered)
		}
	}

	draft, err := actions.DraftProductionAccess(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	identities, err := model.Related[models.Identity](&workspace, "identities").WhereEq("receiving", false).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	sending := make([]sendingIdentity, len(identities))
	for i, identity := range identities {
		sending[i] = sendingIdentity{identity.ID, identity.Name, identity.Kind, identity.Region, identity.Status}
	}

	return inertia.Render("settings/Aws", inertia.Props{
		"draft":                  draft,
		"identities":             sending,
		"connection":             connection,
		"external_id":            externalID,
		"update_permissions_url": updatePermissionsURL,
		"regions":                regions,
		"available":              available,
	})
}
