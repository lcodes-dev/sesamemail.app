package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// pendingCheckouts remembers the Creem checkout an owner last started, so an abandoned one can be pointed out.
func pendingCheckouts(ctx context.Context) error {
	return schema.Alter(ctx, "workspaces", func(table *schema.Blueprint) {
		table.String("pending_checkout_id").Nullable()
		table.Timestamp("pending_checkout_at").Nullable()
	})
}
