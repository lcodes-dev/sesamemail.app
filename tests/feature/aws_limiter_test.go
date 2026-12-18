package feature_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/aws"
	"app/aws/limiter"
	"app/models"
	"app/tests"
)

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
		Update(ctx, db.Values{"value": db.NewJSON(json.RawMessage("0"))}))

	var throttled *aws.ThrottledError
	if err := limiter.Acquire(ctx, "123456789012", "eu-west-1", 5*time.Second); !errors.As(err, &throttled) {
		t.Errorf("acquire = %v; want Throttled", err)
	}
}
