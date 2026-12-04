package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createContactImportsTable(ctx context.Context) error {
	return schema.Create(ctx, "contact_imports", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("list_id").References("contact_lists").CascadeOnDelete()
		table.String("filename")
		table.Boolean("attested")
		table.Enum("status", "queued", "running", "done", "failed").Default("queued")
		for _, count := range []string{"total", "imported", "updated", "invalid", "duplicates", "suppressed"} {
			table.Integer(count).Default(0)
		}
		table.Text("error").Nullable()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()
		table.Timestamp("finished_at").Nullable()

		table.Index("list_id")
	})
}
