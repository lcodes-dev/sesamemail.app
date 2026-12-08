package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addStackColumnsToAwsConnections(ctx context.Context) error {
	return schema.Alter(ctx, "aws_connections", func(table *schema.Blueprint) {
		table.String("external_id_digest").Nullable().Unique()
		table.Text("stack_id").Nullable()
		table.Integer("template_version").Nullable()
		table.Timestamp("credentials_saved_at").Nullable()
	})
}
