package models

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"uuid"
)

// CountUsage adds n to a workspace's count of a metric in a region today, such as accepted sends or bounces.
func CountUsage(ctx context.Context, workspaceID uuid.UUID, region, metric string, n int) error {
	_, err := db.Table("usage_daily").UpsertSet(ctx,
		[]db.Values{{"workspace_id": workspaceID, "region": region, "day": date.Of(date.Now(ctx)), "metric": metric, "count": n}},
		[]string{"workspace_id", "region", "day", "metric"},
		db.Values{"count": db.Raw("usage_daily.count + ?", db.Excluded("count"))},
	)

	return err
}

// CountDrop counts one SNS message Sesame read and threw away today, by why.
func CountDrop(ctx context.Context, reason string) error {
	_, err := db.Table("ingest_drops").UpsertSet(ctx,
		[]db.Values{{"day": date.Of(date.Now(ctx)), "reason": reason, "count": 1}},
		[]string{"day", "reason"},
		db.Values{"count": db.Raw("ingest_drops.count + ?", db.Excluded("count"))},
	)

	return err
}

// FirstReceipt records an SNS message id, and says false when it was already recorded: SNS delivers at least once.
func FirstReceipt(ctx context.Context, snsMessageID string, regionID uuid.UUID) (bool, error) {
	inserted, err := db.Table("inbound_receipts").InsertOrIgnore(ctx,
		db.Values{"sns_message_id": snsMessageID, "connection_region_id": regionID, "received_at": date.Now(ctx)})

	return inserted > 0, err
}
