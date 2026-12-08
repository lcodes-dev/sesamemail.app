package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// sellSendAndEngage rebuilds the billing table for the new plans rather than converting it: billing never ran in
// production.
func sellSendAndEngage(ctx context.Context) error {
	if err := schema.Drop(ctx, "billing_subscriptions"); err != nil {
		return err
	}
	err := schema.Create(ctx, "billing_subscriptions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Unique().Constrained().CascadeOnDelete()
		table.Enum("plan", "send", "send_inbox", "send_marketing", "engage")
		table.Enum("interval", "monthly", "yearly")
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

	err = schema.Alter(ctx, "workspaces", func(table *schema.Blueprint) {
		table.Timestamp("trial_ends_at").Nullable()
		table.Timestamp("trial_reminded_at").Nullable()
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `update workspaces set trial_ends_at = created_at + interval '7 days'`)

	return err
}
