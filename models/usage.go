package models

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"uuid"
)

// UsageMetric is what a usage_daily row counts.
type UsageMetric string

const (
	UsageAccepted   UsageMetric = "accepted"
	UsageSent       UsageMetric = "sent"
	UsageDelivered  UsageMetric = "delivered"
	UsageBounced    UsageMetric = "bounced"
	UsageComplained UsageMetric = "complained"
	UsageOpened     UsageMetric = "opened"
	UsageClicked    UsageMetric = "clicked"
	UsageRejected   UsageMetric = "rejected"
)

// CountUsage adds n to a workspace's count of a metric in a region today, such as accepted sends or bounces.
func CountUsage(ctx context.Context, workspaceID uuid.UUID, region string, metric UsageMetric, n int) error {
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

// FirstHandling records an email in a region's bucket as handled, and says false when it already was: SNS delivers
// at least once, and a check of the bucket finds emails too.
func FirstHandling(ctx context.Context, objectKey string, regionID uuid.UUID) (bool, error) {
	inserted, err := db.Table("inbound_objects").InsertOrIgnore(ctx,
		db.Values{"object_key": objectKey, "connection_region_id": regionID, "handled_at": date.Now(ctx)})

	return inserted > 0, err
}

// WeekOfSending is how much a workspace sent in the last seven days, and how much of it bounced or was reported.
type WeekOfSending struct {
	WorkspaceID uuid.UUID
	Sent        int64
	Bounced     int64
	Complained  int64
}

func (w WeekOfSending) BounceRate() float64 {
	if w.Sent == 0 {
		return 0
	}

	return float64(w.Bounced) / float64(w.Sent)
}

func (w WeekOfSending) ComplaintRate() float64 {
	if w.Sent == 0 {
		return 0
	}

	return float64(w.Complained) / float64(w.Sent)
}

// LastWeekOfSending is every workspace's WeekOfSending, from the daily usage counts.
func LastWeekOfSending(ctx context.Context) ([]WeekOfSending, error) {
	return db.Select[WeekOfSending](ctx, `
		select workspace_id,
			coalesce(sum(count) filter (where metric = ?), 0)::bigint as sent,
			coalesce(sum(count) filter (where metric = ?), 0)::bigint as bounced,
			coalesce(sum(count) filter (where metric = ?), 0)::bigint as complained
		from usage_daily where day >= ? group by workspace_id`,
		UsageSent, UsageBounced, UsageComplained, date.Of(date.Now(ctx)).AddDays(-6))
}

// LastWeekOfSendingFor is one workspace's WeekOfSending, from the daily usage counts.
func LastWeekOfSendingFor(ctx context.Context, workspaceID uuid.UUID) (WeekOfSending, error) {
	rows, err := db.Select[WeekOfSending](ctx, `
		select workspace_id,
			coalesce(sum(count) filter (where metric = ?), 0)::bigint as sent,
			coalesce(sum(count) filter (where metric = ?), 0)::bigint as bounced,
			coalesce(sum(count) filter (where metric = ?), 0)::bigint as complained
		from usage_daily where workspace_id = ? and day >= ? group by workspace_id`,
		UsageSent, UsageBounced, UsageComplained, workspaceID, date.Of(date.Now(ctx)).AddDays(-6))
	if err != nil || len(rows) == 0 {
		return WeekOfSending{WorkspaceID: workspaceID}, err
	}

	return rows[0], nil
}
