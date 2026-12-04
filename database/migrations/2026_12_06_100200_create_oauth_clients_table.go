package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createOauthClientsTable(ctx context.Context) error {
	err := schema.Create(ctx, "oauth_clients", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("client_id").Unique()
		table.String("name")
		table.JSONB("redirect_uris")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "personal_access_tokens", func(table *schema.Blueprint) {
		table.ForeignUUID("oauth_client_id").Nullable().Constrained().CascadeOnDelete()
		table.String("refresh_token_hash").Length(64).Nullable().Unique()
	})
}
