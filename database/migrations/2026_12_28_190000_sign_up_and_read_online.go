package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func signUpAndReadOnline(ctx context.Context) error {
	err := schema.Create(ctx, "signup_forms", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("list_id").References("contact_lists").CascadeOnDelete()
		table.Boolean("enabled").Default(true)
		table.JSONB("settings")
		table.JSONB("allowed_origins")
		table.Timestamps()

		table.Unique("list_id")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "contact_lists", func(table *schema.Blueprint) {
		table.String("archive_slug").Nullable().Unique()
		table.Boolean("archive_enabled").Default(false)
		table.Boolean("archive_indexable").Default(false)
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.Timestamp("published_at").Nullable()
	})
}
