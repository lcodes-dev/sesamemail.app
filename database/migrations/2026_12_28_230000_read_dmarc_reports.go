package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func readDmarcReports(ctx context.Context) error {
	return schema.Create(ctx, "dmarc_reports", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.String("domain")
		table.String("reporter")
		table.String("report_id")
		table.Timestamp("began_at")
		table.Timestamp("ended_at")
		table.JSONB("rows")
		table.Timestamp("created_at")

		table.Unique("workspace_id", "domain", "reporter", "report_id")
		table.Index("workspace_id", "ended_at")
	})
}
