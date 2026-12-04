package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createIdentitiesTables(ctx context.Context) error {
	err := schema.Create(ctx, "identities", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_region_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("aws_connection_id").Constrained().CascadeOnDelete()
		table.String("account_id").Length(12).Nullable()
		table.String("region").Length(32)
		table.Enum("kind", "domain", "email")
		table.String("name")
		table.Enum("status", "pending", "verifying", "verified", "failed")
		table.String("dkim_status").Length(32).Nullable()
		table.String("mail_from_domain").Nullable()
		table.String("mail_from_status").Length(32).Nullable()
		table.String("identity_arn").Nullable()
		table.Text("last_error").Nullable()
		table.Timestamp("next_check_at").Nullable()
		table.Integer("check_attempts").Default(0)
		table.Timestamp("ses_checked_at").Nullable()
		table.Timestamp("verify_deadline_at")
		table.Timestamp("verified_at").Nullable()
		table.Timestamps()

		table.Unique("aws_connection_id", "region", "name")
		table.Index("workspace_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "dns_records", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("identity_id").Constrained().CascadeOnDelete()
		table.Enum("purpose", "dkim", "mail_from_mx", "mail_from_spf", "dmarc")
		table.Enum("record_type", "CNAME", "MX", "TXT")
		table.String("host")
		table.Text("value")
		table.Integer("priority").Nullable()
		table.Enum("status", "pending", "verified", "failed")
		table.Timestamp("checked_at").Nullable()

		table.Unique("identity_id", "purpose", "host")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "senders", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("identity_id").Constrained().CascadeOnDelete()
		table.String("local_part").Length(64)
		table.String("reply_to").Nullable()
		table.Timestamps()

		table.Unique("identity_id", "local_part")
		table.Index("workspace_id")
	})
}
