package jobs

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
)

const (
	orphanAge = 10 * time.Minute
	// queueBehindAfter is how long the oldest waiting job may wait before the queue counts as behind.
	queueBehindAfter = time.Minute
)

// RequeueOrphans dispatches again the messages whose job was lost between commit and push, counted from when the
// job was dispatched or due, whichever is later. Only never-claimed ones:
// a claimed message still has its job, and a second job would find it sending and give up on it as uncertain. While
// the queue itself is behind, a message waiting long is only late, not lost, so nothing is dispatched.
func RequeueOrphans(ctx context.Context) error {
	if behind, err := sendQueueIsBehind(ctx); behind || err != nil {
		return err
	}
	cutoff := date.Now(ctx).Add(-orphanAge)
	orphans, err := model.Query[models.Message]().
		WhereEq("state", models.Queued).
		WhereNull("claimed_at").
		Where("dispatched_at", "<", cutoff).
		WhereGroup(func(q *model.Builder[models.Message]) *model.Builder[models.Message] {
			return q.WhereNull("send_after").OrWhere("send_after", "<", cutoff)
		}).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range orphans {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			now := date.Now(ctx)
			updated, err := model.Query[models.Message]().
				WhereEq("id", orphans[i].ID).
				WhereEq("state", models.Queued).
				WhereNull("claimed_at").
				Update(ctx, db.Values{"dispatched_at": now, "send_after": now})
			if err != nil || updated == 0 {
				return err
			}
			_, err = queue.Dispatch(ctx, SendMessage{MessageID: orphans[i].ID})

			return err
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func sendQueueIsBehind(ctx context.Context) (bool, error) {
	jobs := queue.From(ctx)
	sizes, counted, err := jobs.Sizes(ctx, jobs.DefaultConnection(), SendMessage{}.JobOptions().Queue)
	if err != nil || !counted || sizes.Pending == 0 {
		return false, err
	}

	return sizes.OldestPending.Before(date.Now(ctx).Add(-queueBehindAfter)), nil
}

// GiveUpStaleClaims marks uncertain a send claimed long ago and never finished: it may have reached SES, so it's
// never resent.
func GiveUpStaleClaims(ctx context.Context) error {
	seconds, err := models.Policy[int](ctx, models.PolicySendStaleClaimSeconds)
	if err != nil {
		return err
	}
	cutoff := date.Now(ctx).Add(-time.Duration(seconds) * time.Second)
	stale, err := model.Query[models.Message]().
		WhereEq("state", models.Sending).
		Where("claimed_at", "<", cutoff).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range stale {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			still, err := model.Query[models.Message]().
				WhereEq("id", stale[i].ID).
				WhereEq("state", models.Sending).
				Where("claimed_at", "<", cutoff).
				LockForNoKeyUpdate().
				First(ctx)
			if db.IsNotFound(err) {
				return nil
			} else if err != nil {
				return err
			}

			return finishMessage(ctx, &still, models.Uncertain, "recovered_stale_claim", "")
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func PruneExpiredPayloads(ctx context.Context) error {
	_, err := model.Query[models.TransientPayload]().Where("expires_at", "<", date.Now(ctx)).Delete(ctx)

	return err
}
