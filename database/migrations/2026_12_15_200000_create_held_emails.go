package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createHeldEmails keeps mail that arrives while a workspace's plan has no Inbox, with its raw email, so it's filed
// once Inbox is back: SES keeps the original in the customer's bucket for only 30 days.
func createHeldEmails(ctx context.Context) error {
	return schema.Create(ctx, "held_emails", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("connection_region_id").Constrained().CascadeOnDelete()
		table.Text("object_key")
		table.JSON("recipients")
		table.JSON("verdicts")
		table.Binary("raw")
		table.Timestamps()

		table.Index("workspace_id", "created_at")
	})
}
