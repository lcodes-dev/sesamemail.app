package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTemplateTables(ctx context.Context) error {
	err := schema.Create(ctx, "templates", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("slug")
		table.Enum("kind", "marketing", "transactional")
		table.UUID("draft_version_id").Nullable()
		table.UUID("approved_version_id").Nullable()
		table.Timestamps()

		table.Unique("workspace_id", "slug")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "template_versions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("template_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.Integer("number")
		table.String("subject").Length(998)
		table.Text("html")
		table.Text("text").Nullable()
		table.ForeignUUID("created_by_user").Nullable().References("users").NullOnDelete()
		table.UUID("created_by_token").Nullable()
		table.Enum("source", "ui", "mcp", "api")
		table.Text("note").Nullable()
		table.JSONB("lint").Default("[]")
		table.Timestamp("created_at")

		table.Unique("template_id", "number")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "template_approvals", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("template_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("template_version_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("approved_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("created_at")

		table.Index("template_id")
	})
}
