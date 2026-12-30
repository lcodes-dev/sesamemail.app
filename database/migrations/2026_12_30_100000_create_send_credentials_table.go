package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSendCredentialsTable(ctx context.Context) error {
	return schema.Create(ctx, "send_credentials", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("aws_connection_id").Constrained().CascadeOnDelete()
		table.String("name").Length(80)
		table.String("region").Length(32)
		table.String("iam_user_name").Length(64).Unique()
		table.String("access_key_id").Length(128)
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()

		table.Index("workspace_id")
	})
}
