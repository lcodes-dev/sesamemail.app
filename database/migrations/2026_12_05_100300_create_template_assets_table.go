package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTemplateAssetsTable(ctx context.Context) error {
	return schema.Create(ctx, "template_assets", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("path")
		table.String("filename")
		table.String("content_type")
		table.BigInteger("bytes")
		table.String("sha256").Length(64)
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("created_at")

		table.Unique("workspace_id", "sha256")
	})
}
