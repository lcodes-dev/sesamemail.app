package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWorkspaceRegionsTable(ctx context.Context) error {
	return schema.Create(ctx, "workspace_regions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("connection_region_id").Constrained().CascadeOnDelete()
		table.String("region").Length(32)
		table.Enum("status", "provisioning", "active", "review", "failed")
		table.String("config_set").Nullable()
		table.String("mktg_config_set").Nullable()
		table.String("ses_tenant_name").Nullable()
		table.String("ses_tenant_arn").Nullable()
		table.String("ses_tenant_aws_status").Length(32).Nullable()
		table.Integer("daily_quota").Nullable()
		table.Double("max_rate").Nullable()
		table.Text("provision_error").Nullable()
		table.Timestamps()

		table.Unique("workspace_id", "region")
		table.Index("connection_region_id")
	})
}
