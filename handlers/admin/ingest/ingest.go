package ingest

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/ses/ingest"
)

// Show is how SES events flow back from every connected region.
func Show(r *web.Request) *web.Response {
	regions, err := ingest.Health(r)
	if err != nil {
		return web.Fail(err)
	}
	drops, err := models.DropsInTheLastWeek(r)
	if err != nil {
		return web.Fail(err)
	}
	canOperate, err := auth.Can(r, models.OperatePlatform())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/Ingest", inertia.Props{
		"regions":     regions,
		"drops":       drops,
		"can_operate": canOperate,
	})
}
