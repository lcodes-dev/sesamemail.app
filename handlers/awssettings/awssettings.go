// Package awssettings shows a workspace's AWS connection and its regions.
package awssettings

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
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

	canRequest, err := auth.Can(r, models.RequestProductionAccess(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("settings/Aws", inertia.Props{
		"connection":  connection,
		"external_id": externalID,
		"regions":     regions,
		"can_request": canRequest,
	})
}
