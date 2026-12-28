package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func testSubjects(ctx context.Context) error {
	err := schema.Create(ctx, "campaign_variants", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("campaign_id").Constrained().CascadeOnDelete()
		table.Integer("position")
		table.String("subject").Length(998)
		table.Timestamps()

		table.Unique("campaign_id", "position")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.JSON("subject_test").Nullable()
		table.Timestamp("test_ends_at").Nullable()
		table.ForeignUUID("winner_variant_id").Nullable().References("campaign_variants").NullOnDelete()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "campaign_recipients", func(table *schema.Blueprint) {
		table.ForeignUUID("variant_id").Nullable().References("campaign_variants").NullOnDelete()

		table.Index("variant_id")
	})
}
