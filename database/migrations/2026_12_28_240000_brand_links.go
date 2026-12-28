package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func brandLinks(ctx context.Context) error {
	if err := schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.JSON("listings").Nullable()
		table.Timestamp("listings_checked_at").Nullable()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "tracking_domains", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("connection_region_id").Unique().Constrained().CascadeOnDelete()
		table.String("host")
		table.String("status")
		table.String("certificate_arn").Nullable()
		table.String("certificate_host").Nullable()
		table.String("certificate_value").Nullable()
		table.String("distribution_id").Nullable()
		table.String("distribution_host").Nullable()
		table.Text("error").Nullable()
		table.Timestamp("started_at")
		table.Timestamp("checked_at").Nullable()
		table.Timestamps()
	})
}
