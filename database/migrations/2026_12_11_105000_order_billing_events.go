package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// orderBillingEvents keeps when the Creem event a subscription was last synced from happened, because Creem may
// deliver an older event after a newer one.
func orderBillingEvents(ctx context.Context) error {
	return schema.Alter(ctx, "billing_subscriptions", func(table *schema.Blueprint) {
		table.Timestamp("last_event_at").Nullable()
	})
}
