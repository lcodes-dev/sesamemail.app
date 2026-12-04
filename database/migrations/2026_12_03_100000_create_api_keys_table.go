package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createApiKeysTable(ctx context.Context) error {
	return schema.Create(ctx, "api_keys", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name").Length(80)
		table.String("public_id").Length(12).Unique()
		table.String("key_hash").Length(64).Unique()
		table.String("hint").Length(4)
		table.Enum("scope", "full", "send", "read")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Index("workspace_id")
	})
}
