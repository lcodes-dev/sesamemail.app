package overview

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/ingest"
	"app/models"
)

// Show is sending across every workspace, and what needs a platform admin: noisy workspaces and ingest.
func Show(r *web.Request) *web.Response {
	stats, err := models.StatsOf(r, nil)
	if err != nil {
		return web.Fail(err)
	}
	workspaces, err := models.TrafficOf(r)
	if err != nil {
		return web.Fail(err)
	}
	health, err := ingest.Health(r)
	if err != nil {
		return web.Fail(err)
	}
	eventsLastHour, err := model.Query[models.EmailEvent]().Where("received_at", ">", date.Now(r).Add(-time.Hour)).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/Overview", inertia.Props{
		"stats":            stats,
		"workspaces":       workspaces,
		"ingest":           health,
		"events_last_hour": eventsLastHour,
	})
}
