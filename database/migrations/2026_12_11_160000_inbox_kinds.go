package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// inboxKinds splits inboxes into shared ones, just open or archived, and support ones with the full ticket
// workflow. Every inbox so far was built as a support inbox, so they stay one.
func inboxKinds(ctx context.Context) error {
	err := schema.Alter(ctx, "inboxes", func(table *schema.Blueprint) {
		table.String("kind").Length(16).Default("shared")
	})
	if err != nil {
		return err
	}
	_, err = db.Table("inboxes").Update(ctx, db.Values{"kind": "support"})

	return err
}
