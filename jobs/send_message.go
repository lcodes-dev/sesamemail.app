package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/aws"
	"app/models"
	"app/services"
	"app/webhooks"
)

const (
	pausedWait = time.Minute
	// blockedWait is how long a region waits after SES refused all its sends, as AWS advises for a used-up quota.
	blockedWait = 10 * time.Minute
	// lateAfter is how far past its slot a send may run before it takes a new one: after workers were down, the
	// waiting sends go out at the region's rate instead of all at once.
	lateAfter = 5 * time.Second
	orphanAge = 10 * time.Minute
	// queueBehindAfter is how long the oldest waiting job may wait before the queue counts as behind.
	queueBehindAfter = time.Minute
)

// SendMessage sends one admitted message to SES, at most once.
type SendMessage struct {
	MessageID uuid.UUID
}

func (SendMessage) JobName() string { return "send_message" }

func (SendMessage) JobOptions() queue.Options {
	return queue.Options{Queue: "sends", RetryFor: 24 * time.Hour, MaxErrors: 3, Timeout: time.Minute}
}

// Failed settles a message whose job gave up, so it never waits forever: one still queued never reached SES, one
// left sending may have.
func (j SendMessage) Failed(ctx context.Context, _ error) error {
	message, err := model.Find[models.Message](ctx, j.MessageID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	switch message.State {
	case models.Queued:
		return finishMessage(ctx, &message, models.Rejected, "send_failed")
	case models.Sending:
		return finishMessage(ctx, &message, models.Uncertain, "send_failed")
	}

	return nil
}

func (j SendMessage) Handle(ctx context.Context) error {
	message, claimed, err := claimMessageForSending(ctx, j.MessageID)
	switch {
	case err != nil:
		return err
	case message == nil:
		return nil
	case !claimed:
		// A run that crashed mid-send may have reached SES, so resending could deliver the email twice.
		return finishMessage(ctx, message, models.Uncertain, "recovered_sending_attempt")
	}

	workspace, err := model.Find[models.Workspace](ctx, message.WorkspaceID)
	if err != nil {
		return err
	}
	if workspace.SendingStatus == models.Paused {
		return requeue(ctx, message, pausedWait)
	}
	payload, err := model.Find[models.TransientPayload](ctx, message.ID)
	if db.IsNotFound(err) {
		return finishMessage(ctx, message, models.Rejected, "payload_expired")
	} else if err != nil {
		return err
	}
	content := payload.Content.Value
	suppressed, err := model.Related[models.Suppression](&workspace, "suppressions").WhereIn("email", content.Recipients()).Exists(ctx)
	if err != nil {
		return err
	}
	if suppressed {
		return finishMessage(ctx, message, models.Rejected, "suppressed")
	}

	region, err := model.Find[models.ConnectionRegion](ctx, message.ConnectionRegionID)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if region.Blocked(now) {
		return requeue(ctx, message, region.BlockedUntil.Sub(now))
	}
	if !region.SendingEnabled {
		return requeue(ctx, message, blockedWait)
	}
	if message.SendAfter != nil && now.Sub(*message.SendAfter) > lateAfter {
		return reschedule(ctx, message, &region, 0)
	}

	outcome, err := sendOnce(ctx, message, &workspace, &region, content)
	if _, ok := errors.AsType[*notSent](err); ok {
		// Back to queued, so the retry claims it again instead of treating it as a send that may have happened.
		if updateErr := model.Update(ctx, message, db.Values{"state": models.Queued}); updateErr != nil {
			return updateErr
		}
		return err
	} else if err != nil {
		return err
	}

	return recordOutcome(ctx, message, &region, outcome)
}

// recordOutcome finishes the message as SES answered, or reschedules it when SES throttled it.
func recordOutcome(ctx context.Context, message *models.Message, region *models.ConnectionRegion, outcome aws.SendOutcome) error {
	switch outcome.Kind {
	case aws.Accepted:
		if err := model.Update(ctx, message, db.Values{"ses_message_id": outcome.MessageID}); err != nil {
			return err
		}
		return finishMessage(ctx, message, models.Accepted, "")
	case aws.Throttled:
		return retryThrottled(ctx, message, region)
	case aws.Blocked:
		// The email is fine; the whole region waits, and this email with it.
		sendingOff := outcome.Code == "SendingPausedException" || outcome.Code == "AccountSuspendedException"
		if err := region.Block(ctx, date.Now(ctx).Add(blockedWait), sendingOff); err != nil {
			return err
		}
		return requeue(ctx, message, blockedWait)
	case aws.Rejected:
		return finishMessage(ctx, message, models.Rejected, "ses_rejected:"+outcome.Code)
	}

	// SES may have the email, so sending again could deliver it twice.
	return finishMessage(ctx, message, models.Uncertain, "transport_ambiguous")
}

// retryThrottled gives a throttled send a later slot, backing off each time, until it has been throttled
// send.max_throttle_retries times.
func retryThrottled(ctx context.Context, message *models.Message, region *models.ConnectionRegion) error {
	maxRetries, err := models.Policy[int32](ctx, "send.max_throttle_retries")
	if err != nil {
		return err
	}
	if message.ThrottleCount >= maxRetries {
		return finishMessage(ctx, message, models.Rejected, "throttled")
	}
	throttles := message.ThrottleCount + 1
	if err := model.Update(ctx, message, db.Values{"throttle_count": throttles}); err != nil {
		return err
	}

	return reschedule(ctx, message, region, time.Second<<min(throttles, 6))
}

// notSent is a send that failed before it reached SES, which is always safe to try again.
type notSent struct{ err error }

func (e *notSent) Error() string { return "the email wasn't sent: " + e.err.Error() }
func (e *notSent) Unwrap() error { return e.err }

// sendOnce calls SES and records the attempt and its outcome.
func sendOnce(ctx context.Context, message *models.Message, workspace *models.Workspace, region *models.ConnectionRegion, content models.Payload) (aws.SendOutcome, error) {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return aws.SendOutcome{}, err
	}
	attempts, err := model.Related[models.SendAttempt](message, "send_attempts").Count(ctx)
	if err != nil {
		return aws.SendOutcome{}, err
	}
	attempt := models.SendAttempt{MessageID: message.ID, Ordinal: int32(attempts + 1), StartedAt: date.Now(ctx)}
	if err := model.Create(ctx, &attempt); err != nil {
		return aws.SendOutcome{}, err
	}

	email := content.Outgoing()
	email.ConfigurationSet = deref(region.ConfigSet)
	if content.Marketing {
		email.ConfigurationSet = deref(region.MktgConfigSet)
	}
	email.Tags = append([][2]string{{"sesame_message_id", message.ID.String()}, {"sesame_workspace", workspace.Slug}}, content.Tags...)
	outcome, err := driver.SendEmail(ctx, region.Target(), email)
	if err != nil {
		// The email never left Sesame, so the attempt didn't happen.
		if deleteErr := model.Delete(ctx, &attempt); deleteErr != nil {
			return aws.SendOutcome{}, deleteErr
		}
		return aws.SendOutcome{}, &notSent{err}
	}

	recorded := map[aws.SendOutcomeKind]models.AttemptOutcome{
		aws.Accepted:  models.AttemptAccepted,
		aws.Throttled: models.AttemptThrottled,
		aws.Blocked:   models.AttemptThrottled,
		aws.Rejected:  models.AttemptRejected,
	}[outcome.Kind]
	if recorded == "" {
		recorded = models.AttemptUncertain
	}
	err = model.Update(ctx, &attempt, db.Values{
		"finished_at":    date.Now(ctx),
		"outcome":        recorded,
		"ses_message_id": optional(outcome.MessageID),
		"aws_error_code": optional(outcome.Code),
	})

	return outcome, err
}

// claimMessageForSending locks the message and marks it sending. It returns nil when there's nothing left to do, and claimed false
// when an earlier run already claimed it.
func claimMessageForSending(ctx context.Context, id uuid.UUID) (message *models.Message, claimed bool, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		found, err := model.Query[models.Message]().WhereEq("id", id).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}

		switch found.State {
		case models.Queued:
			message, claimed = &found, true
			err = model.Update(ctx, &found, db.Values{"state": models.Sending, "claimed_at": date.Now(ctx)})
		case models.Sending:
			message = &found
		}

		return err
	})

	return message, claimed, err
}

// reschedule gives the message the region's next send slot, plus wait, and releases the job until then.
func reschedule(ctx context.Context, message *models.Message, region *models.ConnectionRegion, wait time.Duration) error {
	slot, err := region.ReserveSendSlot(ctx)
	if err != nil {
		return err
	}
	sendAfter := slot.Add(wait)
	err = model.Update(ctx, message, db.Values{"state": models.Queued, "send_after": sendAfter, "dispatched_at": date.Now(ctx)})
	if err != nil {
		return err
	}

	return queue.Release(max(sendAfter.Sub(date.Now(ctx)), 0))
}

func requeue(ctx context.Context, message *models.Message, delay time.Duration) error {
	if err := model.Update(ctx, message, db.Values{"state": models.Queued}); err != nil {
		return err
	}

	return queue.Release(delay)
}

func finishMessage(ctx context.Context, message *models.Message, state models.MessageState, reason string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, message, db.Values{
			"state":        state,
			"state_reason": optional(reason),
			"terminal_at":  date.Now(ctx),
		})
		if err != nil {
			return err
		}
		if _, err := model.Query[models.TransientPayload]().WhereEq("message_id", message.ID).Delete(ctx); err != nil {
			return err
		}
		if err := models.FinishCampaignRecipient(ctx, message); err != nil {
			return err
		}

		return notify(ctx, message)
	})
}

// notify tells webhooks what happened to a send, before SES reports anything about delivery.
func notify(ctx context.Context, message *models.Message) error {
	eventType, ok := map[models.MessageState]string{
		models.Accepted: "message.accepted",
		models.Rejected: "message.rejected",
	}[message.State]
	if !ok {
		return nil
	}
	workspace, err := model.Find[models.Workspace](ctx, message.WorkspaceID)
	if err != nil {
		return err
	}

	return webhooks.Notify(ctx, &workspace, eventType, nil, map[string]any{
		"message_id":     message.ID,
		"ses_message_id": message.SesMessageID,
		"client_ref":     message.ClientRef,
		"state":          message.State,
		"state_reason":   message.StateReason,
		"recipients":     message.RecipientsPreview,
	})
}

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
			if err := model.Update(ctx, &orphans[i], db.Values{"dispatched_at": date.Now(ctx), "send_after": date.Now(ctx)}); err != nil {
				return err
			}
			_, err := queue.Dispatch(ctx, SendMessage{MessageID: orphans[i].ID})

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
	seconds, err := models.Policy[int](ctx, "send.stale_claim_seconds")
	if err != nil {
		return err
	}
	stale, err := model.Query[models.Message]().
		WhereEq("state", models.Sending).
		Where("claimed_at", "<", date.Now(ctx).Add(-time.Duration(seconds)*time.Second)).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range stale {
		if err := finishMessage(ctx, &stale[i], models.Uncertain, "recovered_stale_claim"); err != nil {
			return err
		}
	}

	return nil
}

func PruneExpiredPayloads(ctx context.Context) error {
	_, err := model.Query[models.TransientPayload]().Where("expires_at", "<", date.Now(ctx)).Delete(ctx)

	return err
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}

	return *p
}

func optional(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}
