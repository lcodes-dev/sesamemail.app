package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func gateFeaturesByPlan(ctx context.Context) error {
	err := schema.Alter(ctx, "billing_subscriptions", func(table *schema.Blueprint) {
		table.Enum("previous_plan", "send", "send_inbox", "send_marketing", "engage").Nullable()
		table.Timestamp("previous_plan_until").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.String("pause_reason").Nullable()
	})
}
