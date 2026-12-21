package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func guideProductionAccess(ctx context.Context) error {
	return schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.UUID("pa_requested_by").Nullable()
		table.String("pa_contact").Nullable()
		table.Timestamp("pa_reminded_at").Nullable()
	})
}
