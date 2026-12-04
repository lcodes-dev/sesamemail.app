package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRateBucketsTable(ctx context.Context) error {
	return schema.Create(ctx, "rate_buckets", func(table *schema.Blueprint) {
		table.String("key").Primary()
		table.Double("tokens")
		table.Timestamp("updated_at")
	})
}
