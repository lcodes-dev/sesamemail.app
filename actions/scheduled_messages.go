package actions

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
	"app/services"
)

const maxScheduleAhead = 30 * 24 * time.Hour

// scheduledFor is when to send a message its sender wants out later, or nil to send it now.
func scheduledFor(ctx context.Context, at *time.Time) (*time.Time, error) {
	now := date.Now(ctx)
	switch {
	case at == nil || !at.After(now):
		return nil, nil
	case at.Sub(now) > maxScheduleAhead:
		return nil, invalidSend("send_at can be at most 30 days ahead.")
	}

	return at, nil
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}

// ReleaseScheduled queues a scheduled message for sending when its time comes. SendMessage can't wait that long itself:
// its retry window starts when it's dispatched.
type ReleaseScheduled struct {
	MessageID uuid.UUID `json:"message_id"`
}

func (ReleaseScheduled) JobName() string { return "sends.release_scheduled" }

func (ReleaseScheduled) JobOptions() queue.Options {
	return queue.Options{Tries: 10, Backoff: []time.Duration{time.Minute}}
}

func (j ReleaseScheduled) Handle(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		message, err := model.Query[models.Message]().WhereEq("id", j.MessageID).WhereEq("state", models.Scheduled).LockForNoKeyUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}
		region, err := model.Find[models.ConnectionRegion](ctx, message.ConnectionRegionID)
		if err != nil {
			return err
		}
		// A used-up quota doesn't stop it here: SES refuses the email until there's room again, and it waits for that.
		if _, err := region.CountTowardQuota(ctx, int(message.ToCount+message.CcCount+message.BccCount)); err != nil {
			return err
		}
		slot, err := region.ReserveSendSlot(ctx)
		if err != nil {
			return err
		}
		err = model.Update(ctx, &message, db.Values{"state": models.Queued, "send_after": slot, "dispatched_at": date.Now(ctx)})
		if err != nil {
			return err
		}
		_, err = queue.DelayUntil(slot).Dispatch(ctx, services.From(ctx).SendMessageJob(message.ID))

		return err
	})
}

// ReleaseLostSchedules releases the scheduled messages whose job got lost, some minutes after they were due.
func ReleaseLostSchedules(ctx context.Context) error {
	ids, err := model.Query[models.Message]().
		WhereEq("state", models.Scheduled).
		Where("send_after", "<", date.Now(ctx).Add(-10*time.Minute)).
		Pluck[uuid.UUID](ctx, "id")
	if err != nil || len(ids) == 0 {
		return err
	}
	jobs := make([]ReleaseScheduled, len(ids))
	for i, id := range ids {
		jobs[i] = ReleaseScheduled{MessageID: id}
	}
	_, err = queue.Bulk(ctx, jobs)

	return err
}

// CancelMessage stops an email that hasn't gone to SES yet and forgets its content.
func CancelMessage(ctx context.Context, message *models.Message) error {
	cancelled := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		changed, err := model.Query[models.Message]().
			WhereEq("id", message.ID).
			WhereEq("source", models.FromAPI).
			WhereIn("state", []models.MessageState{models.Scheduled, models.Queued}).
			Update(ctx, db.Values{"state": models.Cancelled, "terminal_at": date.Now(ctx)})
		if err != nil || changed == 0 {
			return err
		}
		cancelled = true
		_, err = model.Query[models.TransientPayload]().WhereEq("message_id", message.ID).Delete(ctx)

		return err
	})
	if err != nil {
		return err
	}
	if !cancelled {
		return refuse(http.StatusConflict, "already_sent", "This email already went out, so it can't be cancelled.")
	}
	message.State = models.Cancelled

	return nil
}
