package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func simplifyWorkspaceRoles(ctx context.Context) error {
	err := schema.Alter(ctx, "memberships", func(table *schema.Blueprint) {
		table.Enum("role", "owner", "admin", "developer", "campaign_manager", "member").Change()
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
		update memberships
		set role = case role
			when 'admin' then 'owner'
			when 'owner' then 'owner'
			else 'member'
		end`)
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "memberships", func(table *schema.Blueprint) {
		table.Enum("role", "owner", "member").Change()
	})
}
