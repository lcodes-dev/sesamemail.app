package ingest

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/ingest"
	"app/models"
)

type droppedEvents struct {
	Reason string `json:"reason"`
	Count  int64  `json:"count"`
}

// Show is how SES events flow back from every connected region.
func Show(r *web.Request) *web.Response {
	regions, err := ingest.Health(r)
	if err != nil {
		return web.Fail(err)
	}
	drops, err := db.Select[droppedEvents](r,
		`select reason, sum(count)::bigint as count from ingest_drops where day >= ? group by reason`,
		date.Of(date.Now(r).Add(-7*24*time.Hour)))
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
