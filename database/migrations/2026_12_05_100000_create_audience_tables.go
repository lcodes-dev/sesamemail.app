package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAudienceTables(ctx context.Context) error {
	err := schema.Create(ctx, "contact_lists", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("description").Nullable()
		table.Boolean("double_opt_in").Default(true)
		table.String("from_address").Length(254).Nullable()
		table.Timestamps()

		table.Index("workspace_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "contacts", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("email").Length(254)
		table.String("name").Nullable()
		table.JSONB("attributes").Default("{}")
		table.Enum("status", "active", "bounced", "complained").Default("active")
		table.Timestamps()

		table.Unique("workspace_id", "email")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "list_members", func(table *schema.Blueprint) {
		table.ForeignUUID("list_id").References("contact_lists").CascadeOnDelete()
		table.ForeignUUID("contact_id").Constrained().CascadeOnDelete()
		table.Enum("status", "pending", "subscribed", "unsubscribed")
		table.Timestamp("confirm_sent_at").Nullable()
		table.Timestamp("subscribed_at").Nullable()
		table.Timestamp("unsubscribed_at").Nullable()
		table.Timestamps()

		table.Primary("list_id", "contact_id")
		table.Index("contact_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "consent_records", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("contact_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("list_id").Nullable().References("contact_lists").NullOnDelete()
		table.Enum("kind", "form", "api", "import_attested", "confirmed", "unsubscribed", "admin")
		table.String("ip").Length(64).Nullable()
		table.Text("user_agent").Nullable()
		table.JSONB("detail").Nullable()
		table.Timestamp("created_at")

		table.Index("contact_id", "created_at")
	})
}
