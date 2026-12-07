package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addOriginToSuppressions(ctx context.Context) error {
	return schema.Alter(ctx, "suppressions", func(table *schema.Blueprint) {
		table.String("detail").Nullable()
		table.ForeignUUID("email_event_id").Nullable().References("email_events").NullOnDelete()
		table.String("note").Length(500).Nullable()
	})
}
