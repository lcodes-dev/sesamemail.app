package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func importExistingIdentities(ctx context.Context) error {
	return schema.Alter(ctx, "identities", func(table *schema.Blueprint) {
		table.Boolean("imported").Default(false)
	})
}
