package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// marketingConsent records when a user agreed to get product news, so the newsletter list follows their choice.
func marketingConsent(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("marketing_consent_at").Nullable()
	})
}
