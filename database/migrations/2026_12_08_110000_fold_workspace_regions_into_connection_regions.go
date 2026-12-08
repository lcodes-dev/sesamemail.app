package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func foldWorkspaceRegionsIntoConnectionRegions(ctx context.Context) error {
	if _, err := db.Exec(ctx, `delete from aws_connections where workspace_id is null`); err != nil {
		return err
	}
	err := schema.Alter(ctx, "aws_connections", func(table *schema.Blueprint) {
		table.UUID("workspace_id").Change()
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.ForeignUUID("workspace_id").Nullable().Constrained().CascadeOnDelete()
		table.String("config_set").Nullable()
		table.String("mktg_config_set").Nullable()
		table.Timestamp("archived_at").Nullable()
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		update connection_regions set workspace_id = aws_connections.workspace_id
		from aws_connections where aws_connections.id = connection_regions.aws_connection_id`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		update connection_regions set config_set = workspace_regions.config_set,
			mktg_config_set = workspace_regions.mktg_config_set,
			wiring_status = case workspace_regions.status
				when 'active' then connection_regions.wiring_status
				when 'failed' then 'failed' else 'pending' end,
			wiring_error = coalesce(workspace_regions.provision_error, connection_regions.wiring_error)
		from workspace_regions where workspace_regions.connection_region_id = connection_regions.id`)
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.UUID("workspace_id").Change()
		table.Index("workspace_id")
		table.DropUnique("connection_regions_aws_connection_id_region_unique")
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		create unique index connection_regions_live_region_unique on connection_regions (aws_connection_id, region)
		where archived_at is null`)
	if err != nil {
		return err
	}

	for _, table := range []string{"identities", "messages"} {
		err := schema.Alter(ctx, table, func(table *schema.Blueprint) {
			table.ForeignUUID("connection_region_id").Nullable().Constrained().CascadeOnDelete()
		})
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `
			update `+table+` set connection_region_id = workspace_regions.connection_region_id
			from workspace_regions where workspace_regions.id = `+table+`.workspace_region_id`)
		if err != nil {
			return err
		}
		err = schema.Alter(ctx, table, func(table *schema.Blueprint) {
			table.UUID("connection_region_id").Change()
			table.DropColumn("workspace_region_id")
		})
		if err != nil {
			return err
		}
	}
	err = schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.Index("connection_region_id", "created_at")
	})
	if err != nil {
		return err
	}

	return schema.Drop(ctx, "workspace_regions")
}
