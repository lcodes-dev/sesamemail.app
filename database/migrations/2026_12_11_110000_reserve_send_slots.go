package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// reserveSendSlots gives every email its send time when it is dispatched: a region hands out slots at its rate,
// and campaign mail goes through messages like any other email.
func reserveSendSlots(ctx context.Context) error {
	err := schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.Timestamp("next_send_at").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.Timestamp("send_after").Nullable()
		table.ForeignUUID("campaign_recipient_id").Nullable().Unique().References("campaign_recipients").NullOnDelete()
		table.Enum("source", "api", "test", "system", "inbox", "campaign").Change()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaign_recipients", func(table *schema.Blueprint) {
		table.UUID("message_id").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.Timestamp("fed_until").Nullable()
	})
}
