package overview

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/ingest"
	"app/models"
)

// Show is sending across every tenant, and what needs a platform admin: noisy tenants, limit requests and ingest.
func Show(r *web.Request) *web.Response {
	var account *string
	connection, err := models.ServingConnection(r)
	if err == nil {
		account = connection.AccountID
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}
	stats, err := models.StatsOf(r, nil)
	if err != nil {
		return web.Fail(err)
	}
	tenants, err := models.TenantTrafficOf(r)
	if err != nil {
		return web.Fail(err)
	}
	pending, err := model.Query[models.LimitRequest]().
		WhereEq("status", models.RequestPending).
		OrderBy("created_at").
		With("workspace").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	limitRequests := make([]map[string]any, len(pending))
	for i, request := range pending {
		limitRequests[i] = map[string]any{
			"workspace":       request.Workspace.Name,
			"requested_quota": request.RequestedQuota,
			"created_at":      request.CreatedAt,
		}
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
		"account":          account,
		"stats":            stats,
		"tenants":          tenants,
		"limit_requests":   limitRequests,
		"ingest":           health,
		"events_last_hour": eventsLastHour,
	})
}
