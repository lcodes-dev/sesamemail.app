package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// trackMessageDispatches records when a message's job was last pushed, so the orphan sweep can tell a lost job from
// one that is only waiting its turn.
func trackMessageDispatches(ctx context.Context) error {
	err := schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.Timestamp("dispatched_at").Nullable()
	})
	if err != nil {
		return err
	}
	_, err = db.Table("messages").WhereNull("dispatched_at").Update(ctx, db.Values{"dispatched_at": db.Raw("created_at")})

	return err
}
