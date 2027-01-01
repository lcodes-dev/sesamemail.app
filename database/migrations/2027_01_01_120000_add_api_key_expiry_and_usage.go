package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addApiKeyExpiryAndUsage(ctx context.Context) error {
	if err := schema.Alter(ctx, "api_keys", func(table *schema.Blueprint) {
		table.Timestamp("expires_at").Nullable()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "api_key_usage_daily", func(table *schema.Blueprint) {
		table.ForeignUUID("api_key_id").Constrained().CascadeOnDelete()
		table.Date("day")
		table.Integer("requests").Default(0)
		table.Integer("errors").Default(0)

		table.Primary("api_key_id", "day")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "api_key_failures", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("api_key_id").Constrained().CascadeOnDelete()
		table.Text("method")
		table.Text("path")
		table.Integer("status")
		table.Text("error_code").Nullable()
		table.Text("error_message").Nullable()
		table.Integer("duration_ms").Default(0)
		table.Timestamp("created_at")

		table.Index("workspace_id", "created_at")
		table.Index("api_key_id", "created_at")
	})
}
