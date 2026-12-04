package feature_test

import (
	"testing"
	"time"

	"app/models"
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
