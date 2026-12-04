package jobs

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
	"app/services"
	"app/services/aws"
	"app/webhooks"
)

const (
	rateWait   = time.Second
	pausedWait = time.Minute
	orphanAge  = 10 * time.Minute
)

// SendMessage sends one admitted message to SES, at most once.
type SendMessage struct {
	MessageID uuid.UUID
}

func (SendMessage) JobName() string { return "send_message" }

func (SendMessage) JobOptions() queue.Options {
	return queue.Options{RetryFor: 24 * time.Hour, MaxErrors: 3}
}

func (j SendMessage) Handle(ctx context.Context) error {
	message, claimed, err := claim(ctx, j.MessageID)
	switch {
	case err != nil:
		return err
	case message == nil:
		return nil
	case !claimed:
		// A run that crashed mid-send may have reached SES, so resending could deliver the email twice.
		return finish(ctx, message, models.Uncertain, "recovered_sending_attempt")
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
		return reject(ctx, message, "payload_expired")
	} else if err != nil {
		return err
	}
	content := payload.Content.Value
	suppressed, err := model.Related[models.Suppression](&workspace, "suppressions").WhereIn("email", content.Recipients()).Exists(ctx)
	if err != nil {
		return err
	}
	if suppressed {
		return reject(ctx, message, "suppressed")
	}

	workspaceRegion, err := model.Find[models.WorkspaceRegion](ctx, message.WorkspaceRegionID)
	if err != nil {
		return err
	}
	connectionRegion, err := model.Find[models.ConnectionRegion](ctx, workspaceRegion.ConnectionRegionID)
	if err != nil {
		return err
	}
	allowed, err := RateAllows(ctx, &workspaceRegion, &connectionRegion)
	if err != nil {
		return err
	}
	if !allowed {
		return requeue(ctx, message, rateWait)
	}

	outcome, err := sendOnce(ctx, message, &workspace, &workspaceRegion, &connectionRegion, content)
	if err != nil {
		return err
	}

	switch outcome.Kind {
	case aws.Accepted:
		if err := model.Update(ctx, message, db.Values{"ses_message_id": outcome.MessageID}); err != nil {
			return err
		}
		return finish(ctx, message, models.Accepted, "")
	case aws.Throttled:
		maxRetries, err := models.Policy[int32](ctx, "send.max_throttle_retries")
		if err != nil {
			return err
		}
		if message.ThrottleCount >= maxRetries {
			return reject(ctx, message, "throttled")
		}
		throttles := message.ThrottleCount + 1
		if err := model.Update(ctx, message, db.Values{"throttle_count": throttles}); err != nil {
			return err
		}
		return requeue(ctx, message, time.Second<<min(throttles, 6))
	case aws.Rejected:
		return reject(ctx, message, "ses_rejected:"+outcome.Code)
	}

	// SES may have the email, so sending again could deliver it twice.
	return finish(ctx, message, models.Uncertain, "transport_ambiguous")
}

// sendOnce calls SES and records the attempt and its outcome.
func sendOnce(ctx context.Context, message *models.Message, workspace *models.Workspace, workspaceRegion *models.WorkspaceRegion, connectionRegion *models.ConnectionRegion, content models.Payload) (aws.SendOutcome, error) {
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
	email.ConfigurationSet = deref(workspaceRegion.ConfigSet)
	email.Tenant = deref(workspaceRegion.SesTenantName)
	email.Tags = [][2]string{{"sesame_message_id", message.ID.String()}, {"sesame_workspace", workspace.Slug}}
	outcome := driver.SendEmail(ctx, connectionRegion.Target(), email)

	recorded := map[aws.SendOutcomeKind]models.AttemptOutcome{
		aws.Accepted:  models.AttemptAccepted,
		aws.Throttled: models.AttemptThrottled,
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

// claim locks the message and marks it sending. It returns nil when there's nothing left to do, and claimed false
// when an earlier run already claimed it.
func claim(ctx context.Context, id uuid.UUID) (message *models.Message, claimed bool, err error) {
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

// RateAllows takes a token from both the connection region and the workspace region buckets.
func RateAllows(ctx context.Context, workspaceRegion *models.WorkspaceRegion, connectionRegion *models.ConnectionRegion) (bool, error) {
	fraction, err := models.Policy[float64](ctx, "send.account_rate_fraction")
	if err != nil {
		return false, err
	}
	accountRate := connectionRegion.MaxRate * fraction
	workspaceRate := accountRate
	if workspaceRegion.MaxRate != nil {
		workspaceRate = min(*workspaceRegion.MaxRate, accountRate)
	}

	for _, bucket := range []models.RateBucket{
		{Key: "send:" + connectionRegion.ID.String(), Rate: accountRate, Burst: max(accountRate, 1)},
		{Key: "send:" + workspaceRegion.ID.String(), Rate: workspaceRate, Burst: max(workspaceRate, 1)},
	} {
		taken, err := bucket.Take(ctx)
		if err != nil || !taken {
			return false, err
		}
	}

	return true, nil
}

func requeue(ctx context.Context, message *models.Message, delay time.Duration) error {
	if err := model.Update(ctx, message, db.Values{"state": models.Queued}); err != nil {
		return err
	}

	return queue.Release(delay)
}

func reject(ctx context.Context, message *models.Message, reason string) error {
	err := services.From(ctx).Billing.Release(ctx, message.WorkspaceID, message.ID, message.RecipientCount())
	if err != nil {
		return err
	}

	return finish(ctx, message, models.Rejected, reason)
}

func finish(ctx context.Context, message *models.Message, state models.MessageState, reason string) error {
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

// RequeueOrphans dispatches again the messages whose job was lost between commit and push. Only never-claimed ones:
// a claimed message still has its job, and a second job would find it sending and give up on it as uncertain.
func RequeueOrphans(ctx context.Context) error {
	orphans, err := model.Query[models.Message]().
		WhereEq("state", models.Queued).
		WhereNull("claimed_at").
		Where("created_at", "<", date.Now(ctx).Add(-orphanAge)).
		Pluck[uuid.UUID](ctx, "id")
	if err != nil {
		return err
	}

	for _, id := range orphans {
		if _, err := queue.Dispatch(ctx, SendMessage{MessageID: id}); err != nil {
			return err
		}
	}

	return nil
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
		if err := finish(ctx, &stale[i], models.Uncertain, "recovered_stale_claim"); err != nil {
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
