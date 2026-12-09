package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func collectCampaignReplies(ctx context.Context) error {
	return schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.ForeignUUID("reply_inbox_id").Nullable().References("inboxes").NullOnDelete()
	})
}
