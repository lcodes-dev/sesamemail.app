package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCampaignTables(ctx context.Context) error {
	err := schema.Create(ctx, "campaigns", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Enum("status", "draft", "scheduled", "sending", "paused", "completed", "cancelled").Default("draft")
		table.ForeignUUID("list_id").References("contact_lists")
		table.ForeignUUID("template_version_id").Constrained()
		table.String("from_address").Length(254)
		table.ForeignUUID("identity_id").Nullable().Constrained().NullOnDelete()
		table.String("region").Length(32)
		table.String("subject_override").Length(998).Nullable()
		table.Timestamp("scheduled_at").Nullable()
		table.Double("rate").Default(10)
		for _, count := range []string{"total", "sent", "failed", "uncertain"} {
			table.Integer(count).Default(0)
		}
		table.Timestamp("started_at").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.ForeignUUID("paused_by").Nullable().References("users").NullOnDelete()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Index("workspace_id")
		table.Index("status", "scheduled_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "campaign_recipients", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("campaign_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("contact_id").Constrained().CascadeOnDelete()
		table.String("email").Length(254)
		table.Enum("status", "queued", "sending", "sent", "failed", "uncertain", "skipped", "cancelled").Default("queued")
		table.Integer("attempts").Default(0)
		table.Timestamp("next_attempt_at").Nullable()
		table.Text("last_error").Nullable()
		table.String("ses_message_id").Nullable()
		table.Timestamp("sent_at").Nullable()
		table.Timestamps()

		table.Unique("campaign_id", "contact_id")
		table.Index("campaign_id", "status", "next_attempt_at")
	})
}
