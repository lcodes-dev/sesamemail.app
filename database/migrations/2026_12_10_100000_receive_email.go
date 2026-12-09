package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func receiveEmail(ctx context.Context) error {
	err := schema.Alter(ctx, "identities", func(table *schema.Blueprint) {
		table.Boolean("receiving").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "dns_records", func(table *schema.Blueprint) {
		table.Enum("purpose", "dkim", "mail_from_mx", "mail_from_spf", "dmarc", "inbound_mx").Change()
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.Enum("receiving_status", "pending", "ready", "failed").Nullable()
		table.Text("receiving_error").Nullable()
		table.String("inbound_bucket").Nullable()
		table.String("inbound_topic_arn").Nullable()
		table.String("inbound_queue_url").Nullable()
		table.String("inbound_rule_set").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "ingest_drops", func(table *schema.Blueprint) {
		table.Enum("reason",
			"unregistered_source", "unregistered_config_set", "malformed",
			"inbound_malformed", "inbound_unregistered_source", "inbound_virus", "inbound_unknown_address",
		).Change()
	})
}
