package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func dnsSetup(ctx context.Context) error {
	return schema.Alter(ctx, "identities", func(table *schema.Blueprint) {
		table.String("dns_provider").Nullable()
		table.Timestamp("dns_setup_started_at").Nullable()
	})
}
