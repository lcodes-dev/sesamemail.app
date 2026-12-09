package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createInboxTables(ctx context.Context) error {
	err := schema.Create(ctx, "inboxes", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("identity_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("local_part").Length(64)
		table.Boolean("forwarded").Default(true)
		table.Text("signature").Nullable()
		table.Boolean("auto_reply").Default(false)
		table.Text("auto_reply_text").Nullable()
		table.String("forward_code").Length(32).Nullable()
		table.Text("forward_link").Nullable()
		table.Timestamp("forward_set_up_at").Nullable()
		table.Timestamp("forward_confirmed_at").Nullable()
		table.Timestamp("last_email_at").Nullable()
		table.Timestamps()

		table.Unique("identity_id", "local_part")
		table.Index("workspace_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "conversations", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("inbox_id").Constrained().CascadeOnDelete()
		table.Integer("number")
		table.String("subject").Length(998)
		table.Enum("status", "open", "waiting", "closed", "spam").Default("open")
		table.Enum("priority", "none", "low", "medium", "high", "urgent").Default("none")
		table.ForeignUUID("assignee_id").Nullable().References("users").NullOnDelete()
		table.ForeignUUID("contact_id").Nullable().Constrained().NullOnDelete()
		table.ForeignUUID("campaign_id").Nullable().Constrained().NullOnDelete()
		table.String("customer_email").Length(254)
		table.String("customer_name").Nullable()
		table.String("preview").Length(200).Default("")
		table.Boolean("last_from_us").Default(false)
		table.Timestamp("last_message_at")
		table.Timestamps()

		table.Unique("workspace_id", "number")
		table.Index("workspace_id", "status", "last_message_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "conversation_messages", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("conversation_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.Enum("kind", "inbound", "outbound", "note", "draft")
		table.ForeignUUID("author_id").Nullable().References("users").NullOnDelete()
		table.String("author_label").Nullable()
		table.String("from_email").Length(254)
		table.String("from_name").Nullable()
		table.JSONB("to_addresses")
		table.JSONB("cc_addresses")
		table.String("subject").Length(998)
		table.Text("text")
		table.Text("html").Nullable()
		table.String("message_id_header").Length(998).Nullable()
		table.String("in_reply_to").Length(998).Nullable()
		table.Text("references").Nullable()
		table.JSONB("verdicts")
		table.JSONB("attachments")
		table.String("raw_key").Length(1024).Nullable()
		table.ForeignUUID("message_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()

		table.Index("conversation_id", "created_at")
		table.Index("workspace_id", "message_id_header")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "saved_replies", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("body")
		table.Timestamps()

		table.Index("workspace_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "workspaces", func(table *schema.Blueprint) {
		table.Integer("conversation_count").Default(0)
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.Enum("source", "api", "test", "system", "inbox").Change()
	})
}
