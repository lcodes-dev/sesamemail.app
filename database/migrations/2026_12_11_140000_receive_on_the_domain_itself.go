package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// receiveOnTheDomainItself marks a domain whose own MX points at SES, so every address on it reaches Sesame
// without an in. sub-domain.
func receiveOnTheDomainItself(ctx context.Context) error {
	return schema.Alter(ctx, "identities", func(table *schema.Blueprint) {
		table.Boolean("receives_directly").Default(false)
	})
}
