package directsending

import (
	"net/http"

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
	if workspace.Mode != models.Byo {
		return web.Abort(http.StatusNotFound)
	}

	active, err := model.Related[models.WorkspaceRegion](&workspace, "regions").
		WhereEq("status", models.WorkspaceRegionActive).
		OrderBy("region").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions := make([]map[string]any, len(active))
	for i, region := range active {
		regions[i] = map[string]any{
			"region":            region.Region,
			"smtp_host":         "email-smtp." + region.Region + ".amazonaws.com",
			"configuration_set": region.ConfigSet,
		}
	}

	return inertia.Render("direct_sending/Show", inertia.Props{"regions": regions})
}
