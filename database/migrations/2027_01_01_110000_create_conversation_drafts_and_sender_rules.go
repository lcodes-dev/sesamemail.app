package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createConversationDraftsAndSenderRules(ctx context.Context) error {
	err := schema.Create(ctx, "conversation_drafts", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("conversation_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("author_id").Nullable().References("users").NullOnDelete()
		table.Text("source").Default("user")
		table.Text("body")
		table.Timestamps()

		table.Unique("conversation_id")
		table.Index("workspace_id", "updated_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sender_rules", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.Text("pattern")
		table.Text("kind")
		table.Text("source").Default("manual")
		table.Text("reason").Nullable()
		table.Integer("hits").Default(0)
		table.Timestamp("last_hit_at").Nullable()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("workspace_id", "pattern")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "ingest_drops", func(table *schema.Blueprint) {
		table.Enum("reason",
			"unregistered_source", "unregistered_config_set", "malformed",
			"inbound_malformed", "inbound_unregistered_source", "inbound_virus", "inbound_unknown_address",
			"inbound_not_in_plan", "inbound_blocked_sender",
		).Change()
	})
}
