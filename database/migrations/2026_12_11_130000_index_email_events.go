package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// indexEmailEvents covers the campaign page's event counts and a contact's sends in a conversation, which
// otherwise read every event of the workspace.
func indexEmailEvents(ctx context.Context) error {
	return schema.Alter(ctx, "email_events", func(table *schema.Blueprint) {
		table.Index("campaign_id", "event_type")
		table.Index("workspace_id", "recipient")
	})
}
