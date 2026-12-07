package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBillingTables(ctx context.Context) error {
	err := schema.Create(ctx, "billing_subscriptions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Unique().Constrained().CascadeOnDelete()
		table.Enum("plan", "own_aws", "managed")
		table.Enum("status", "active", "trialing", "past_due", "unpaid", "paused", "scheduled_cancel", "canceled", "expired", "disputed")
		table.String("creem_subscription_id").Nullable().Unique()
		table.String("creem_customer_id").Nullable()
		table.String("product_id")
		table.Timestamp("current_period_start").Nullable()
		table.Timestamp("current_period_end").Nullable()
		table.Timestamp("past_due_since").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "billing_events", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String("event_type").Length(64)
		table.Timestamp("received_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "usage_records", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.UUID("reference").Unique()
		table.Integer("emails")
		table.UUID("report_id").Nullable().Index()
		table.Timestamp("reported_at").Nullable()
		table.Timestamp("created_at")

		table.Index("workspace_id", "created_at")
	})
}
