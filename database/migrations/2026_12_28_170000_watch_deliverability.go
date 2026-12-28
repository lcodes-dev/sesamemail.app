package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func watchDeliverability(ctx context.Context) error {
	err := schema.Create(ctx, "provider_results", func(table *schema.Blueprint) {
		table.ForeignUUID("campaign_id").Constrained().CascadeOnDelete()
		table.String("provider").Length(32)
		table.ForeignUUID("identity_id").Constrained().CascadeOnDelete()
		table.Integer("readers")
		table.Integer("opened")
		table.Integer("clicked")
		table.Double("open_ratio").Nullable()
		table.Double("click_ratio").Nullable()
		table.String("verdict").Length(32)
		table.Timestamp("created_at")

		table.Primary("campaign_id", "provider")
		table.Index("identity_id", "provider", "created_at")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "placement_tests", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("campaign_id").Constrained().CascadeOnDelete()
		table.String("email").Length(254)
		table.String("provider").Length(32)
		table.String("landed").Length(32).Nullable()
		table.Timestamps()

		table.Unique("campaign_id", "email")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "postmaster_connections", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Unique()
		table.ForeignUUID("connected_by").Nullable().References("users").NullOnDelete()
		table.Text("refresh_token")
		table.Text("last_error").Nullable()
		table.Timestamp("pulled_at").Nullable()
		table.Timestamps()

		table.Foreign("workspace_id").References("workspaces").CascadeOnDelete()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "postmaster_domains", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("domain")
		table.Boolean("found").Default(false)
		table.String("verdict").Length(32).Nullable()
		table.String("reason").Length(64).Nullable()
		table.Timestamp("alerted_at").Nullable()
		table.Timestamps()

		table.Unique("workspace_id", "domain")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "postmaster_days", func(table *schema.Blueprint) {
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("domain")
		table.Date("day")
		table.Double("spam_rate").Nullable()
		table.Double("error_rate").Nullable()

		table.Primary("workspace_id", "domain", "day")
	})
	if err != nil {
		return err
	}

	return db.Table("policy_parameters").Insert(ctx, db.Values{
		"key": "deliverability.show_spam_verdicts", "value": db.NewJSON(false),
		"description": "Show and announce when a provider probably files mail as spam. Off while the detector is being measured",
	})
}
