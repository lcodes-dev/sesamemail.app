package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createOperatorAcceptancesTable(ctx context.Context) error {
	return schema.Create(ctx, "operator_acceptances", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("aws_connection_id").Constrained().CascadeOnDelete()
		table.String("statement_version").Length(32)
		table.IPAddress("ip").Nullable()
		table.Timestamp("accepted_at")

		table.Index("aws_connection_id")
	})
}
