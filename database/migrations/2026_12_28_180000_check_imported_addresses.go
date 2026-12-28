package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func checkImportedAddresses(ctx context.Context) error {
	return schema.Alter(ctx, "contact_imports", func(table *schema.Blueprint) {
		table.Boolean("checked").Default(false)
		table.Integer("flagged").Default(0)
		table.JSONB("flagged_examples").Nullable()
	})
}
