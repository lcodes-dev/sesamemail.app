package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWorkspacesTable(ctx context.Context) error {
	err := schema.Create(ctx, "workspaces", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("slug").Length(40).Unique()
		table.String("name")
		table.Enum("mode", "byo", "tenant")
		table.Enum("sending_status", "sandbox", "active", "paused", "suspended")
		table.Text("status_note").Nullable()
		table.String("home_region").Length(32)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "memberships", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("user_id").Constrained().CascadeOnDelete()
		table.Enum("role", "owner", "admin", "developer", "campaign_manager", "viewer")
		table.Enum("status", "active", "invited")
		table.String("invite_token_hash").Length(64).Nullable().Unique()
		table.ForeignUUID("invited_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("invited_at").Nullable()
		table.Timestamps()

		table.Unique("workspace_id", "user_id")
		table.Index("user_id")
	})
}
