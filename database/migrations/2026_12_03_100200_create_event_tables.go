package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createEventTables(ctx context.Context) error {
	err := schema.Create(ctx, "inbound_receipts", func(table *schema.Blueprint) {
		table.String("sns_message_id").Primary()
		table.ForeignUUID("connection_region_id").Constrained().CascadeOnDelete()
		table.Timestamp("received_at").Index()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "email_events", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("region").Length(32)
		table.ForeignUUID("message_id").Nullable().Constrained().NullOnDelete()
		table.UUID("campaign_id").Nullable()
		table.UUID("campaign_recipient_id").Nullable()
		table.Enum("stream", "transactional", "marketing", "external")
		table.Enum("event_type", "send", "reject", "bounce", "complaint", "delivery", "delivery_delay",
			"open", "click", "rendering_failure", "subscription")
		table.String("subtype").Length(64).Nullable()
		table.String("recipient")
		table.String("ses_message_id")
		table.Text("detail").Nullable()
		table.String("client_ref").Nullable()
		table.JSONB("payload")
		table.Timestamp("occurred_at")
		table.Timestamp("received_at")

		table.Index("workspace_id", "occurred_at", "id")
		table.Index("message_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "ingest_drops", func(table *schema.Blueprint) {
		table.Date("day")
		table.Enum("reason", "unregistered_source", "unregistered_config_set", "malformed")
		table.BigInteger("count").Default(0)

		table.Primary("day", "reason")
	})
}
