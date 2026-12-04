package models

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// RateBucket is a token bucket kept in the database, so every process shares it.
type RateBucket struct {
	Key   string
	Rate  float64
	Burst float64
}

// Take is one statement, so concurrent callers can't overdraw the bucket...
func (b RateBucket) Take(ctx context.Context) (bool, error) {
	now := date.Now(ctx)

	taken, err := db.Select[float64](ctx, `
		insert into rate_buckets (key, tokens, updated_at) values (?, ?, ?)
		on conflict (key) do update
		set tokens = least(?, rate_buckets.tokens + extract(epoch from (?::timestamp - rate_buckets.updated_at)) * ?) - 1,
			updated_at = ?
		where least(?, rate_buckets.tokens + extract(epoch from (?::timestamp - rate_buckets.updated_at)) * ?) >= 1
		returning tokens`,
		b.Key, b.Burst-1, now, b.Burst, now, b.Rate, now, b.Burst, now, b.Rate)

	return len(taken) > 0, err
}
