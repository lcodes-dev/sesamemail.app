package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func dropScopeFromApiKeys(ctx context.Context) error {
	return schema.Alter(ctx, "api_keys", func(table *schema.Blueprint) {
		table.DropColumn("scope")
	})
}
