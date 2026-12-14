// Package limiter keeps Sesame under the SES control-plane rate, which AWS enforces per account and region.
package limiter

import (
	"context"
	"errors"
	"math"
	"time"

	"go.laravel.com/rate"

	"app/aws"
	"app/models"
)

const wait = 1500 * time.Millisecond

// ControlPlane is keyed by connection rather than account: an account has at most one connection, so it's the
// same limit, and a connection is known before its account is.
func ControlPlane(ctx context.Context, target aws.Target) error {
	return Acquire(ctx, target.Connection.String(), target.Region, wait)
}

// Acquire takes one call's turn under the limit, waiting up to wait for it. A call that would wait longer gets a
// ThrottledError, which a workflow step turns into a retry a little later.
func Acquire(ctx context.Context, scope, region string, wait time.Duration) error {
	perSecond, err := models.Policy[float64](ctx, models.PolicyAWSControlPlaneRPS)
	if err != nil {
		return err
	}

	key := "ses_api:" + scope + ":" + region
	if math.IsInf(perSecond, 0) || math.IsNaN(perSecond) || perSecond <= 0 {
		return &aws.ThrottledError{Key: key}
	}
	oneCall := rate.Per(1, time.Duration(float64(time.Second)/perSecond))
	started := time.Now()

	for {
		_, err := rate.Attempt(ctx, key, oneCall)
		tooMany, throttled := errors.AsType[*rate.TooManyAttemptsError](err)
		if !throttled {
			return err
		}
		if time.Since(started)+tooMany.RetryAfter > wait {
			return &aws.ThrottledError{Key: key}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(tooMany.RetryAfter):
		}
	}
}
