package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func dnsFound(ctx context.Context) error {
	return schema.Alter(ctx, "identities", func(table *schema.Blueprint) {
		table.Timestamp("dns_found_at").Nullable()
	})
}
