package migrations

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// keepReceivedMail keeps received email for longer than its bucket's first 30 days, and remembers which emails
// Sesame already handled so one it missed can be told apart and imported.
func keepReceivedMail(ctx context.Context) error {
	err := schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.Integer("inbound_keep_days").Nullable()
		table.Timestamp("inbound_checked_at").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "conversation_messages", func(table *schema.Blueprint) {
		table.Boolean("files_gone").Default(false)
		table.Index("raw_key")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "inbound_objects", func(table *schema.Blueprint) {
		table.String("object_key").Length(1024).Primary()
		table.ForeignUUID("connection_region_id").Constrained().CascadeOnDelete()
		table.Timestamp("handled_at").Index()
	})
	if err != nil {
		return err
	}
	// Until now every bucket deleted its emails after 30 days.
	_, err = db.Table("conversation_messages").WhereNotNull("raw_key").
		Where("created_at", "<", date.Now(ctx).AddDate(0, 0, -30)).
		Update(ctx, db.Values{"files_gone": true})
	if err != nil {
		return err
	}

	return db.Table("policy_parameters").Insert(ctx, db.Values{
		"key": "inbound.keep_days", "value": db.NewJSON(365), "description": "Days received email stays in the account's bucket",
	})
}
