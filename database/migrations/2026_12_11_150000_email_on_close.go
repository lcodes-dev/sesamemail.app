package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// emailOnClose lets an inbox tell the customer when their conversation is closed.
func emailOnClose(ctx context.Context) error {
	return schema.Alter(ctx, "inboxes", func(table *schema.Blueprint) {
		table.Boolean("close_email").Default(false)
		table.Text("close_email_text").Nullable()
	})
}
