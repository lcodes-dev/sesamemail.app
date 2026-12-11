package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// dropRateBuckets removes the hand-made token buckets: sends take slots on their region, and the SES
// control-plane limit uses the framework's rate limiter.
func dropRateBuckets(ctx context.Context) error {
	return schema.DropIfExists(ctx, "rate_buckets")
}
