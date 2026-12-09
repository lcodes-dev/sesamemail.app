// Package limiter keeps Sesame under the SES control-plane rate, which AWS enforces per account and region.
package limiter

import (
	"context"
	"math"
	"time"

	"app/internal/aws"
	"app/models"
)

const wait = 1500 * time.Millisecond

// ControlPlane is keyed by connection rather than account: an account has at most one connection, so it's the
// same bucket, and a connection is known before its account is.
func ControlPlane(ctx context.Context, target aws.Target) error {
	return Acquire(ctx, target.Connection.String(), target.Region, wait)
}

func Acquire(ctx context.Context, scope, region string, wait time.Duration) error {
	rate, err := models.Policy[float64](ctx, "aws.control_plane_rps")
	if err != nil {
		return err
	}

	key := "ses_api:" + scope + ":" + region
	if math.IsInf(rate, 0) || math.IsNaN(rate) || rate <= 0 {
		return &aws.ThrottledError{Key: key}
	}

	bucket := models.RateBucket{Key: key, Rate: rate, Burst: 1}
	started := time.Now()

	for {
		taken, err := bucket.Take(ctx)
		if err != nil || taken {
			return err
		}

		left := wait - time.Since(started)
		if left <= 0 {
			return &aws.ThrottledError{Key: key}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(time.Duration(float64(time.Second)/rate), left)):
		}
	}
}
