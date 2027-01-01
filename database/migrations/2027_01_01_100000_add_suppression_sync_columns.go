package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addSuppressionSyncColumns(ctx context.Context) error {
	return schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.Timestamp("suppressions_synced_at").Nullable()
		table.Text("suppression_sync_error").Nullable()
	})
}
