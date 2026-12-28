package migrations

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func automateEmails(ctx context.Context) error {
	err := schema.Create(ctx, "contact_events", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("contact_id").Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.JSONB("properties").Default("{}")
		table.Timestamp("occurred_at")
		table.Timestamp("created_at")

		table.Index("workspace_id", "name", "occurred_at")
		table.Index("contact_id", "name", "occurred_at")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "automations", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("kind")
		table.String("status").Default("draft")
		table.ForeignUUID("list_id").Nullable().References("contact_lists")
		table.String("from_address").Default("")
		table.JSONB("draft")
		table.UUID("version_id").Nullable()
		table.Text("problem").Nullable()
		table.Timestamp("next_entry_at").Nullable()
		table.ForeignUUID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Index("workspace_id", "status")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "automation_versions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("automation_id").Constrained().CascadeOnDelete()
		table.Integer("number")
		table.JSONB("flow")
		table.ForeignUUID("published_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("created_at")

		table.Unique("automation_id", "number")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "enrollments", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("automation_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("version_id").References("automation_versions").CascadeOnDelete()
		table.ForeignUUID("contact_id").Constrained().CascadeOnDelete()
		table.String("status").Default("running")
		table.String("reason").Nullable()
		table.JSONB("properties").Default("{}")
		table.String("step_id").Nullable()
		table.String("waiting_for").Nullable()
		table.Timestamp("wake_at").Nullable()
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("automation_id", "started_at")
		table.Index("contact_id", "status")
		table.Index("status", "wake_at")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "enrollment_steps", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("enrollment_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("automation_id").Constrained().CascadeOnDelete()
		table.String("step_id")
		table.String("outcome")
		table.Text("detail").Nullable()
		table.ForeignUUID("message_id").Nullable().Index().Constrained().NullOnDelete()
		table.Timestamp("created_at")

		table.Index("enrollment_id", "created_at")
		table.Index("automation_id", "step_id")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.ForeignUUID("contact_id").Nullable().Index().Constrained().NullOnDelete()
		table.Enum("source", "api", "test", "system", "inbox", "campaign", "automation").Change()
	})
	if err != nil {
		return err
	}

	return db.Table("policy_parameters").Insert(ctx, db.Values{
		"key": "automations.entries_per_minute", "value": db.NewJSON(1000), "updated_at": date.Now(ctx),
		"description": "How many people can start one automation in a minute. More than that start a little later.",
	})
}
