package ingest

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/services/aws"
)

type droppedEvents struct {
	Reason string `json:"reason"`
	Count  int64  `json:"count"`
}

// Show is how SES events are flowing in, per region: last event, backlog and dead letters.
func Show(r *web.Request) *web.Response {
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}
	connections, err := model.Query[models.AwsConnection]().With("workspace").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	regions := []map[string]any{}
	for _, connection := range connections {
		sorted, err := connection.SortedRegions(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, region := range sorted {
			regions = append(regions, row(r, driver, &connection, &region))
		}
	}
	drops, err := db.Select[droppedEvents](r,
		`select reason, sum(count)::bigint as count from ingest_drops where day >= ? group by reason`,
		date.Of(date.Now(r).Add(-7*24*time.Hour)))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/Ingest", inertia.Props{"regions": regions, "drops": drops})
}

func row(ctx context.Context, queue aws.EventQueue, connection *models.AwsConnection, region *models.ConnectionRegion) map[string]any {
	depth := func(url *string) *int64 {
		if url == nil {
			return nil
		}
		depth, err := queue.Depth(ctx, region.Target(), *url)
		if err != nil {
			return nil
		}
		return &depth
	}
	var deadLetters *string
	if region.QueueURL != nil {
		deadLetters = new(*region.QueueURL + "-dlq")
	}
	var workspace *string
	if connection.Workspace != nil {
		workspace = &connection.Workspace.Name
	}

	return map[string]any{
		"id":                region.ID,
		"workspace":         workspace,
		"account_id":        connection.AccountID,
		"connection_status": connection.Status,
		"region":            region.Region,
		"wiring_status":     region.WiringStatus,
		"last_event_at":     region.LastEventAt,
		"backlog":           depth(region.QueueURL),
		"dead_letters":      depth(deadLetters),
	}
}
