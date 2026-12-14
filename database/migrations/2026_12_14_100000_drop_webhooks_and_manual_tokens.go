package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// dropWebhooksAndManualTokens removes outbound webhooks and the access tokens people made by hand: AI apps sign in
// over OAuth, so every token left belongs to one app in one workspace and may edit templates.
func dropWebhooksAndManualTokens(ctx context.Context) error {
	for _, table := range []string{"webhook_deliveries", "webhook_secrets", "webhook_endpoints"} {
		if err := schema.DropIfExists(ctx, table); err != nil {
			return err
		}
	}
	if _, err := db.Table("policy_parameters").WhereEq("key", "webhooks.allow_private_targets").Delete(ctx); err != nil {
		return err
	}
	if _, err := db.Table("personal_access_tokens").WhereNull("oauth_client_id").Delete(ctx); err != nil {
		return err
	}
	if _, err := db.Table("personal_access_tokens").WhereNull("workspace_id").Delete(ctx); err != nil {
		return err
	}

	return schema.Alter(ctx, "personal_access_tokens", func(table *schema.Blueprint) {
		table.DropColumn("abilities")
		table.UUID("workspace_id").Change()
		table.UUID("oauth_client_id").Change()
	})
}
