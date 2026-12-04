package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPersonalAccessTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "personal_access_tokens", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_id").Nullable().Constrained().CascadeOnDelete()
		table.String("name")
		table.String("public_id").Unique()
		table.String("token_hash").Length(64).Unique()
		table.String("hint").Length(4)
		table.JSONB("abilities")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
	})
}
