package regions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if workspace.Mode != models.Byo {
		return web.Abort(http.StatusNotFound)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	regions := []models.ConnectionRegion{}
	var accountID *string
	if connection != nil {
		accountID = connection.AccountID
		if regions, err = connection.SortedRegions(r); err != nil {
			return web.Fail(err)
		}
	}

	sendingFrom, err := model.Related[models.Identity](&workspace, "identities").Pluck[string](r, "region")
	if err != nil {
		return web.Fail(err)
	}
	identities := map[string]int{}
	for _, region := range sendingFrom {
		identities[region]++
	}

	canManage, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	canRequest, err := auth.Can(r, models.RequestProductionAccess(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("regions/Index", inertia.Props{
		"connected":   connection != nil,
		"account_id":  accountID,
		"regions":     regions,
		"identities":  identities,
		"can_manage":  canManage,
		"can_request": canRequest,
	})
}
