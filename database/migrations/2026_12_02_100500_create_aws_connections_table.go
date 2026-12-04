package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAwsConnectionsTable(ctx context.Context) error {
	err := schema.Create(ctx, "aws_connections", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Nullable().Constrained().CascadeOnDelete()
		table.Boolean("serves_tenants").Default(false)
		table.Enum("credential_mode", "workload", "static", "assume_role")
		table.String("role_arn").Nullable()
		table.Text("external_id").Nullable()
		table.String("access_key_id").Length(128).Nullable()
		table.Text("secret_access_key").Nullable()
		table.String("account_id").Length(12).Nullable().Unique()
		table.Integer("credential_version").Default(1)
		table.Enum("status", "pending", "ready", "degraded", "failed")
		table.Text("last_error").Nullable()
		table.Timestamp("last_verified_at").Nullable()
		table.Timestamps()

		table.Unique("workspace_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("aws_connection_id").Constrained().CascadeOnDelete()
		table.String("region").Length(32)
		table.Enum("status", "enabling", "sandbox", "review", "production", "failed")
		table.Enum("wiring_status", "pending", "ready", "failed")
		table.Text("wiring_error").Nullable()
		table.String("topic_arn").Nullable()
		table.String("queue_url").Nullable()
		table.String("queue_arn").Nullable()
		table.String("subscription_arn").Nullable()
		table.String("enforcement_status").Length(16).Nullable()
		table.Boolean("sending_enabled").Default(false)
		table.Double("max_24h").Default(0)
		table.Double("max_rate").Default(0)
		table.Double("sent_24h").Default(0)
		table.Timestamp("quota_checked_at").Nullable()
		table.String("pa_mail_type").Length(16).Nullable()
		table.String("pa_website_url").Nullable()
		table.Text("pa_use_case").Nullable()
		table.String("pa_case_id").Nullable()
		table.String("pa_review_status").Length(16).Nullable()
		table.Timestamp("pa_requested_at").Nullable()
		table.Timestamp("last_event_at").Nullable()
		table.Timestamps()

		table.Unique("aws_connection_id", "region")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "provision_steps", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("subject_type").Length(32)
		table.UUID("subject_id")
		table.String("label")
		table.Enum("status", "running", "ok", "failed")
		table.Text("detail").Nullable()
		table.Timestamp("created_at")

		table.Index("subject_type", "subject_id")
	})
}
