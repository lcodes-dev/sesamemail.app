package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func relayMailgunMail(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		alter table campaigns alter column list_id drop not null, alter column template_version_id drop not null;
		alter table campaign_recipients alter column contact_id drop not null`)
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.String("relay_key").Nullable()

		table.Unique("workspace_id", "relay_key")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "relayed_emails", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("campaign_id").Constrained().CascadeOnDelete()
		table.String("digest").Length(64)
		table.JSONB("content")
		table.Timestamp("created_at")

		table.Unique("campaign_id", "digest")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaign_recipients", func(table *schema.Blueprint) {
		table.ForeignUUID("relayed_email_id").Nullable().Constrained().CascadeOnDelete()
		table.JSONB("vars").Nullable()
		table.String("reference").Nullable()
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `create unique index campaign_recipients_relayed_once on campaign_recipients (campaign_id, email) where contact_id is null`)
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.JSONB("relayed").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "relay_opt_outs", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("email").Length(254)
		table.ForeignUUID("campaign_recipient_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("created_at")

		table.Unique("workspace_id", "email")
	})
}
