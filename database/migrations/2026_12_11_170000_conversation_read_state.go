package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// conversationReadState marks a conversation unread until someone on the team opens it. Open conversations whose
// latest message is the customer's start out unread, as the list showed them before.
func conversationReadState(ctx context.Context) error {
	err := schema.Alter(ctx, "conversations", func(table *schema.Blueprint) {
		table.Boolean("unread").Default(false)
	})
	if err != nil {
		return err
	}
	_, err = db.Table("conversations").WhereEq("status", "open").WhereEq("last_from_us", false).
		Update(ctx, db.Values{"unread": true})

	return err
}
