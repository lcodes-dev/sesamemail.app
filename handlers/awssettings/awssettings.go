// Package awssettings shows the details of a workspace's AWS connection and its event delivery per region.
package awssettings

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/onboarding"
)

func Show(r *web.Request) *web.Response {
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
	if setup != nil && connection != nil && connection.PermissionsOutdated() {
		updatePermissionsURL = new(setup.UpdateURL(*connection.StackID))
	}

	return inertia.Render("settings/Aws", inertia.Props{
		"connection":             connection,
		"external_id":            externalID,
		"update_permissions_url": updatePermissionsURL,
		"regions":                regions,
	})
}
