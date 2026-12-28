package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createWebhooks stores where a workspace's activity is sent and each delivery of it, and gives API keys an access
// list. Keys made before had access to sending, lists and contacts, and keep exactly that.
func createWebhooks(ctx context.Context) error {
	err := schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.Text("url")
		table.String("description").Nullable()
		table.Text("secret")
		table.Text("previous_secret").Nullable()
		table.Timestamp("previous_secret_expires_at").Nullable()
		table.JSON("event_types")
		table.Boolean("enabled").Default(true)
		table.String("disabled_reason").Nullable()
		table.Timestamp("failing_since").Nullable()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Index("workspace_id")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "webhook_deliveries", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("endpoint_id").References("webhook_endpoints").CascadeOnDelete()
		table.String("event_type").Length(64)
		table.JSONB("payload")
		table.String("status").Length(16).Default("pending")
		table.Integer("attempts").Default(0)
		table.Timestamp("next_attempt_at").Nullable()
		table.Integer("status_code").Nullable()
		table.Text("error").Nullable()
		table.Text("response").Nullable()
		table.Timestamp("created_at")
		table.Timestamp("delivered_at").Nullable()

		table.Index("status", "next_attempt_at")
		table.Index("endpoint_id", "created_at")
		table.Index("created_at")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "api_keys", func(table *schema.Blueprint) {
		table.JSONB("scopes").Default(db.Raw(`'["send", "marketing"]'`))
	})

	return err
}
