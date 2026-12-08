package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func removeTenantMode(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		update workspaces set sending_status = case sending_status
			when 'sandbox' then 'active' when 'suspended' then 'paused' else sending_status end`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		delete from policy_parameters
		where key like 'tenant.%' or key in ('guardrail.applies_to_byo', 'aws.ses_price_per_1000_usd')`)
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "workspaces", func(table *schema.Blueprint) {
		table.DropColumn("mode")
		table.Enum("sending_status", "active", "paused").Change()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "memberships", func(table *schema.Blueprint) {
		table.Enum("role", "owner", "admin", "developer", "campaign_manager").Change()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "workspace_regions", func(table *schema.Blueprint) {
		table.DropColumn("ses_tenant_name", "ses_tenant_arn", "ses_tenant_aws_status", "daily_quota")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "aws_connections", func(table *schema.Blueprint) {
		table.DropColumn("serves_tenants")
	})
	if err != nil {
		return err
	}

	for _, table := range []string{"limit_requests", "operator_acceptances", "usage_records"} {
		if err := schema.Drop(ctx, table); err != nil {
			return err
		}
	}

	return nil
}
