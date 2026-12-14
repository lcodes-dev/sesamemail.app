package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// inboundNotInPlan lets a received email be counted as dropped because the workspace's plan has no Inbox add-on.
func inboundNotInPlan(ctx context.Context) error {
	return schema.Alter(ctx, "ingest_drops", func(table *schema.Blueprint) {
		table.Enum("reason",
			"unregistered_source", "unregistered_config_set", "malformed",
			"inbound_malformed", "inbound_unregistered_source", "inbound_virus", "inbound_unknown_address",
			"inbound_not_in_plan",
		).Change()
	})
}
