package ingest

import (
	"cmp"
	"context"
	"slices"
	"time"

	"go.laravel.com/model"
	"uuid"

	"app/models"
)

// RegionHealth is how events flow in from one region of a connected account.
type RegionHealth struct {
	ID           uuid.UUID           `json:"id"`
	Account      *string             `json:"account"`
	AccountID    *string             `json:"account_id"`
	Readable     bool                `json:"readable"`
	Region       string              `json:"region"`
	WiringStatus models.WiringStatus `json:"wiring_status"`
	LastEventAt  *time.Time          `json:"last_event_at"`
}

// Health lists every connected region and its webhook ingest status.
func Health(ctx context.Context) ([]RegionHealth, error) {
	connections, err := model.Query[models.AwsConnection]().With("workspace", "connection_regions").Get(ctx)
	if err != nil {
		return nil, err
	}

	var result []RegionHealth
	for _, connection := range connections {
		sorted := slices.Clone(connection.ConnectionRegions)
		slices.SortFunc(sorted, func(a, b models.ConnectionRegion) int {
			return cmp.Compare(a.Region, b.Region)
		})
		for _, region := range sorted {
			result = append(result, regionHealth(&connection, &region))
		}
	}

	return result, nil
}

// HealthForConnection lists one connection's regions and their webhook ingest status.
func HealthForConnection(_ context.Context, connection *models.AwsConnection, regions []models.ConnectionRegion) ([]RegionHealth, error) {
	if connection == nil || len(regions) == 0 {
		return []RegionHealth{}, nil
	}

	result := make([]RegionHealth, len(regions))
	for i := range regions {
		result[i] = regionHealth(connection, &regions[i])
	}

	return result, nil
}

func regionHealth(connection *models.AwsConnection, region *models.ConnectionRegion) RegionHealth {
	health := RegionHealth{
		ID:           region.ID,
		AccountID:    connection.AccountID,
		Readable:     connection.Status != models.ConnectionDegraded,
		Region:       region.Region,
		WiringStatus: region.WiringStatus,
		LastEventAt:  region.LastEventAt,
	}
	if connection.Workspace != nil {
		health.Account = &connection.Workspace.Name
	}

	return health
}
