package deadletterreplays

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
	"app/services"
)

type Replay struct {
	ConnectionRegionID uuid.UUID `json:"connection_region_id"`
}

func (f *Replay) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ConnectionRegionID, rule.Required))
}

// Store sends a region's dead letters back through ingest, once whatever failed them is fixed.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.OperatePlatform()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Replay]()
	if err != nil {
		return web.Fail(err)
	}

	region, err := model.Find[models.ConnectionRegion](r, form.ConnectionRegionID)
	if db.IsNotFound(err) {
		return web.Fail(actions.Invalid("connection_region_id", "That region no longer exists."))
	} else if err != nil {
		return web.Fail(err)
	}
	if region.QueueARN == nil {
		return web.Fail(actions.Invalid("connection_region_id", "That region has no event queue."))
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}
	if err := driver.Redrive(r, region.Target(), *region.QueueARN+"-dlq"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Replaying dead letters in "+region.Region+".")

	return web.RedirectRoute("admin.settings.show")
}
