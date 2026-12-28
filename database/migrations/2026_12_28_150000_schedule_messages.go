package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func scheduleMessages(ctx context.Context) error {
	return schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.Enum("state", "scheduled", "queued", "sending", "accepted", "rejected", "uncertain", "cancelled").Change()
	})
}
