package feature_test

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services/aws"
	"app/services/aws/limiter"
	"app/tests"
)

func TestABucketRefillsAtItsRate(t *testing.T) {
	client := tests.New(t)
	bucket := models.RateBucket{Key: "test", Rate: 0.8, Burst: 1}

	take := func(want bool) {
		t.Helper()
		if got, err := bucket.Take(client.Context()); got != want || err != nil {
			t.Errorf("take = %v, %v; want %v", got, err, want)
		}
	}

	client.Freeze()
	take(true)
	take(false)

	client.Travel(time.Second)
	take(false)

	client.Travel(300 * time.Millisecond)
	take(true)
}

func TestTheSESLimiterGivesUpAfterItsWait(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.Freeze()

	check(limiter.Acquire(ctx, "123456789012", "eu-west-1", 0))

	var throttled *aws.ThrottledError
	if err := limiter.Acquire(ctx, "123456789012", "eu-west-1", 0); !errors.As(err, &throttled) {
		t.Errorf("second acquire = %v; want Throttled", err)
	}

	check(limiter.Acquire(ctx, "123456789012", "us-east-1", 0))
}

func TestTheSESLimiterWaitsForTheNextToken(t *testing.T) {
	ctx := tests.New(t).Context()

	check(limiter.Acquire(ctx, "123456789012", "eu-west-1", 0))
	check(limiter.Acquire(ctx, "123456789012", "eu-west-1", 3*time.Second))
}

func TestAZeroRateRefusesInsteadOfWaitingForever(t *testing.T) {
	ctx := tests.New(t).Context()
	must(model.Query[models.PolicyParameter]().
		WhereEq("key", "aws.control_plane_rps").
		Update(ctx, db.Values{"value": db.NewJSON(0)}))

	var throttled *aws.ThrottledError
	if err := limiter.Acquire(ctx, "123456789012", "eu-west-1", 5*time.Second); !errors.As(err, &throttled) {
		t.Errorf("acquire = %v; want Throttled", err)
	}
}
