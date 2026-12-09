package settings

import (
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/aws/onboarding"
	"app/models"
	"app/services"
)

// AWS shows the details of a workspace's AWS connection and its event delivery per region.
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

	return inertia.Render("settings/Aws", inertia.Props{
		"connection":             connection,
		"external_id":            externalID,
		"update_permissions_url": updatePermissionsURL,
		"regions":                regions,
		"available":              available,
	})
}
