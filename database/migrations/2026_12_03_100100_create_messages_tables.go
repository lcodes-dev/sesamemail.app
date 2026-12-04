package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMessagesTables(ctx context.Context) error {
	err := schema.Create(ctx, "messages", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_region_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("identity_id").Nullable().Constrained().NullOnDelete()
		table.String("region").Length(32)
		table.Enum("source", "api", "test", "system")
		table.ForeignUUID("api_key_id").Nullable().Constrained().NullOnDelete()
		table.String("idempotency_key_digest").Length(64).Nullable()
		table.String("request_digest").Length(64)
		table.String("from_address")
		table.Integer("to_count")
		table.Integer("cc_count")
		table.Integer("bcc_count")
		table.String("recipients_preview")
		table.String("client_ref").Nullable()
		table.Enum("state", "queued", "sending", "accepted", "rejected", "uncertain")
		table.String("state_reason").Length(64).Nullable()
		table.String("ses_message_id").Nullable().Index()
		table.Integer("throttle_count").Default(0)
		table.String("last_event").Length(32).Nullable()
		table.Timestamp("last_event_at").Nullable()
		table.Timestamp("claimed_at").Nullable()
		table.Timestamp("terminal_at").Nullable()
		table.Timestamps()

		table.Unique("workspace_id", "idempotency_key_digest")
		table.Index("workspace_id", "created_at")
		table.Index("workspace_region_id", "created_at")
		table.Index("state", "updated_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "send_attempts", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("message_id").Constrained().CascadeOnDelete()
		table.Integer("ordinal")
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()
		table.Enum("outcome", "accepted", "rejected", "uncertain", "throttled").Nullable()
		table.Integer("http_status").Nullable()
		table.String("aws_error_code").Nullable()
		table.String("aws_request_id").Nullable()
		table.String("ses_message_id").Nullable()

		table.Unique("message_id", "ordinal")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "transient_payloads", func(table *schema.Blueprint) {
		table.ForeignUUID("message_id").Primary().Constrained().CascadeOnDelete()
		table.Text("content")
		table.Timestamp("expires_at").Index()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "suppressions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("email")
		table.Enum("reason", "bounce", "complaint", "manual")
		table.String("source").Nullable()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("created_at")

		table.Unique("workspace_id", "email")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "usage_daily", func(table *schema.Blueprint) {
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("region").Length(32)
		table.Date("day")
		table.Enum("metric", "accepted", "sent", "delivered", "bounced", "complained", "opened", "clicked", "rejected")
		table.BigInteger("count").Default(0)

		table.Primary("workspace_id", "region", "day", "metric")
	})
}
