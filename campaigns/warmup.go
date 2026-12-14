package campaigns

import (
	"context"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"uuid"

	"app/models"
)

// Warmup is how much campaign mail a sending identity may still send today. Mailbox providers distrust a sender
// whose volume jumps, so an identity starts at warmup.first_day emails a day and may grow by warmup.daily_growth
// over its busiest day of the last 30.
type Warmup struct {
	Limited   bool
	Cap       int
	SentToday int
}

// Left is how many more emails the identity may send today.
func (w Warmup) Left() int {
	if !w.Limited {
		return math.MaxInt
	}

	return max(w.Cap-w.SentToday, 0)
}

func warmupOf(ctx context.Context, identityID uuid.UUID) (Warmup, error) {
	enabled, err := models.Policy[bool](ctx, models.PolicyWarmupEnabled)
	if err != nil || !enabled {
		return Warmup{}, err
	}
	firstDay, err := models.Policy[int](ctx, models.PolicyWarmupFirstDay)
	if err != nil {
		return Warmup{}, err
	}
	growth, err := models.Policy[float64](ctx, models.PolicyWarmupDailyGrowth)
	if err != nil {
		return Warmup{}, err
	}

	today := date.Now(ctx).UTC().Truncate(24 * time.Hour)
	history, err := db.Select[struct {
		Busiest int
		Today   int
	}](ctx, `
		with days as (
			select (created_at at time zone 'UTC')::date as day, count(*) as sent
			from messages
			where identity_id = ? and created_at >= ? and state <> ?
			group by 1
		)
		select coalesce(max(sent) filter (where day < ?::date), 0)::bigint as busiest,
		       coalesce(sum(sent) filter (where day >= ?::date), 0)::bigint as today
		from days`,
		identityID, today.AddDate(0, 0, -30), models.Rejected, today, today)
	if err != nil {
		return Warmup{}, err
	}

	return Warmup{
		Limited:   true,
		Cap:       max(firstDay, int(float64(history[0].Busiest)*growth)),
		SentToday: history[0].Today,
	}, nil
}
