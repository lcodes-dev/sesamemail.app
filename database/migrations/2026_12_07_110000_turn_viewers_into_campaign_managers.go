package migrations

import (
	"context"

	"go.laravel.com/db"
)

func turnViewersIntoCampaignManagers(ctx context.Context) error {
	_, err := db.Exec(ctx, "update memberships set role = 'campaign_manager' where role = 'viewer'")

	return err
}
