package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func checkCampaignLinks(ctx context.Context) error {
	err := schema.Create(ctx, "link_checks", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("template_version_id").Constrained().CascadeOnDelete()
		table.Integer("broken").Default(0)
		table.Integer("warnings").Default(0)
		table.JSON("results")
		table.JSON("notes")
		table.Timestamp("checked_at").Nullable()
		table.Timestamp("started_at").Nullable()
		table.Timestamps()

		table.Unique("template_version_id")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.JSON("link_tags").Nullable()
		table.Boolean("sends_broken_links").Default(false)
	})
}
