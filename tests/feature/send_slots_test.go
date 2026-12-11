package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

	"app/models"
	"app/tests"
)

func TestSendSlotsKeepToTheRegionsRate(t *testing.T) {
	client := tests.New(t)
	client.Freeze()
	_, workspace := tests.Member(client, models.Owner)
	region := tests.SendingRegion(client, &workspace, "eu-west-1")
	ctx := client.Context()
	now := date.Now(ctx).Truncate(time.Microsecond)
	interval := time.Second / 10

	first := must(region.ReserveSendSlots(ctx, 1, interval))
	if !first.Equal(now) {
		t.Errorf("a new region's first slot = %v; want now, %v", first, now)
	}
	var last time.Time
	for range 200 {
		last = must(region.ReserveSendSlots(ctx, 1, interval))
	}
	if spread := last.Sub(now); spread < 19*time.Second || spread > 20*time.Second {
		t.Errorf("201 slots at 10 a second spread over %v; want about 19 s", spread)
	}

	client.Travel(2 * time.Hour)
	if slot, want := must(region.ReserveSendSlots(ctx, 5, interval)), now.Add(2*time.Hour-time.Second); !slot.Equal(want) {
		t.Errorf("after a quiet spell the slot = %v; want %v, so a second's burst goes at once", slot, want)
	}
}
