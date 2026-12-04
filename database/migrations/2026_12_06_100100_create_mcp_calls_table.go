package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMcpCallsTable(ctx context.Context) error {
	return schema.Create(ctx, "mcp_calls", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignUUID("personal_access_token_id").Constrained().CascadeOnDelete()
		table.String("tool")
		table.String("summary")
		table.Timestamp("created_at")

		table.Index("workspace_id", "created_at")
	})
}
