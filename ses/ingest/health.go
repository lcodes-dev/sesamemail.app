package ingest

import (
	"cmp"
	"context"
	"slices"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/task"
	"uuid"

	"app/models"
	"app/services"
)

const healthConcurrency = 16

// RegionHealth is how events flow in from one region of a connected account.
type RegionHealth struct {
	ID           uuid.UUID           `json:"id"`
	Account      *string             `json:"account"`
	AccountID    *string             `json:"account_id"`
	Readable     bool                `json:"readable"`
	Region       string              `json:"region"`
	WiringStatus models.WiringStatus `json:"wiring_status"`
	LastEventAt  *time.Time          `json:"last_event_at"`
	Waiting      *int64              `json:"waiting"`
	DeadLetters  *int64              `json:"dead_letters"`
}

// Health lists every connected region, with what waits in its queue and its dead-letter queue.
func Health(ctx context.Context) ([]RegionHealth, error) {
	connections, err := model.Query[models.AwsConnection]().With("workspace", "connection_regions").Get(ctx)
	if err != nil {
		return nil, err
	}

	var targets []healthTarget
	for _, connection := range connections {
		sorted := slices.Clone(connection.ConnectionRegions)
		slices.SortFunc(sorted, func(a, b models.ConnectionRegion) int {
			return cmp.Compare(a.Region, b.Region)
		})
		for _, region := range sorted {
			targets = append(targets, healthTarget{connection: connection, region: region})
		}
	}

	return healthForTargets(ctx, targets)
}

// HealthForConnection lists one connection's regions with what waits in each region's queue and dead-letter queue.
func HealthForConnection(ctx context.Context, connection *models.AwsConnection, regions []models.ConnectionRegion) ([]RegionHealth, error) {
	if connection == nil || len(regions) == 0 {
		return []RegionHealth{}, nil
	}

	targets := make([]healthTarget, len(regions))
	for i, region := range regions {
		targets[i] = healthTarget{connection: *connection, region: region}
	}

	return healthForTargets(ctx, targets)
}

type healthTarget struct {
	connection models.AwsConnection
	region     models.ConnectionRegion
}

func healthForTargets(ctx context.Context, targets []healthTarget) ([]RegionHealth, error) {
	if len(targets) == 0 {
		return []RegionHealth{}, nil
	}

	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}

	return task.Map(ctx, targets, healthConcurrency, func(ctx context.Context, item healthTarget) (RegionHealth, error) {
		depth := func(suffix string) *int64 {
			if item.region.QueueURL == nil {
				return nil
			}
			depth, err := driver.Depth(ctx, item.region.Target(), *item.region.QueueURL+suffix)
			if err != nil {
				return nil
			}
			return &depth
		}
		health := RegionHealth{
			ID:           item.region.ID,
			AccountID:    item.connection.AccountID,
			Readable:     item.connection.Status != models.ConnectionDegraded,
			Region:       item.region.Region,
			WiringStatus: item.region.WiringStatus,
			LastEventAt:  item.region.LastEventAt,
			Waiting:      depth(""),
			DeadLetters:  depth("-dlq"),
		}
		if item.connection.Workspace != nil {
			health.Account = &item.connection.Workspace.Name
		}

		return health, nil
	})
}
