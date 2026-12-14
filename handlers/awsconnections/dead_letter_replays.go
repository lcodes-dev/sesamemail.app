package awsconnections

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/models"
	"app/services"
)

type ReplayDeadLetters struct {
	ConnectionRegionID uuid.UUID `json:"connection_region_id"`
}

func (f *ReplayDeadLetters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ConnectionRegionID, rule.Required))
}

// DeadLetterReplays sends one of the workspace's region dead-letter queues back through ingest.
type DeadLetterReplays struct{}

func (DeadLetterReplays) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ReplayDeadLetters]()
	if err != nil {
		return web.Fail(err)
	}

	region, err := model.Related[models.ConnectionRegion](&workspace, "connection_regions").
		WhereEq("id", form.ConnectionRegionID).
		First(r)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	} else if err != nil {
		return web.Fail(err)
	}
	if region.QueueARN == nil {
		return web.Invalid("connection_region_id", "That region has no event queue.")
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}
	if err := driver.Redrive(r, region.Target(), *region.QueueARN+"-dlq"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Replaying dead letters in "+region.Region+".")

	return web.RedirectRoute("settings.aws", "workspace", &workspace)
}
