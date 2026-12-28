package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func writeInMarkdownAndFromFeeds(ctx context.Context) error {
	err := schema.Alter(ctx, "workspaces", func(table *schema.Blueprint) {
		table.JSONB("email_layout").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "templates", func(table *schema.Blueprint) {
		table.String("format").Default("html")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "template_versions", func(table *schema.Blueprint) {
		table.Text("markdown").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "feeds", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("list_id").References("contact_lists").CascadeOnDelete()
		table.Text("url")
		table.String("title")
		table.String("mode")
		table.Integer("weekday").Default(1)
		table.Integer("hour").Default(9)
		table.String("time_zone").Default("UTC")
		table.String("from_address")
		table.ForeignUUID("segment_id").Nullable().Constrained().NullOnDelete()
		table.ForeignUUID("template_id").Nullable().Constrained().NullOnDelete()
		table.Boolean("auto_send").Default(false)
		table.Timestamp("next_at").Index()
		table.Timestamp("read_at").Nullable()
		table.Text("problem").Nullable()
		table.Integer("failures").Default(0)
		table.Timestamps()

		table.Unique("list_id")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "feed_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignUUID("feed_id").Constrained().CascadeOnDelete()
		table.String("key")
		table.Text("title")
		table.Timestamp("created_at")

		table.Unique("feed_id", "key")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.ForeignUUID("feed_id").Nullable().Constrained().NullOnDelete()
	})
}
