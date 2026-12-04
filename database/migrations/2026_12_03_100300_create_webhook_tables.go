package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebhookTables(ctx context.Context) error {
	err := schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("url").Length(2048)
		table.JSONB("event_types")
		table.Boolean("enabled").Default(true)
		table.Timestamps()

		table.Index("workspace_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "webhook_secrets", func(table *schema.Blueprint) {
		table.ForeignUUID("workspace_id").Primary().Constrained().CascadeOnDelete()
		table.Text("secret")
		table.Text("previous_secret").Nullable()
		table.Timestamp("previous_expires_at").Nullable()
		table.Timestamp("rotated_at").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "webhook_deliveries", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("endpoint_id").References("webhook_endpoints").CascadeOnDelete()
		table.UUID("event_id").Nullable()
		table.String("event_type").Length(64)
		table.JSONB("payload")
		table.Enum("status", "pending", "delivered", "failed")
		table.Integer("attempts").Default(0)
		table.Integer("response_code").Nullable()
		table.Integer("duration_ms").Nullable()
		table.Text("last_error").Nullable()
		table.Timestamp("created_at").Index()
		table.Timestamp("delivered_at").Nullable()

		table.Index("endpoint_id", "created_at")
	})
}
