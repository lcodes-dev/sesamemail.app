package campaigns

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
)

const (
	feedInterval = time.Second
	// idleInterval is how often a campaign that can't send for now looks again, such as during a subject test or at
	// the day's warm-up cap.
	idleInterval = time.Minute
)

// FeedCampaign feeds one sending campaign at its configured rate, re-dispatching itself until the campaign
// finishes or pauses. When no campaign is sending, nothing runs.
type FeedCampaign struct {
	CampaignID uuid.UUID `json:"campaign_id"`
}

func (FeedCampaign) JobName() string { return "campaigns.feed" }

func (FeedCampaign) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{5 * time.Second}, Timeout: time.Minute}
}

func (j FeedCampaign) Handle(ctx context.Context) error {
	var next time.Duration
	_, err := cache.Lock("campaigns:feed:"+j.CampaignID.String(), time.Minute).Run(ctx, func(ctx context.Context) error {
		var feedErr error
		next, feedErr = FeedOne(ctx, j.CampaignID)
		return feedErr
	})
	if err != nil || next == 0 {
		return err
	}
	_, err = queue.Delay(next).Dispatch(ctx, j)

	return err
}

// FeedOne runs one feed tick for a single campaign and says when the next one is due: never, once it stopped sending.
func FeedOne(ctx context.Context, campaignID uuid.UUID) (time.Duration, error) {
	campaign, err := model.Find[models.Campaign](ctx, campaignID)
	if db.IsNotFound(err) {
		return 0, nil
	}
	if err != nil || campaign.Status != models.CampaignSending {
		return 0, err
	}
	feedErr := feedOne(ctx, &campaign)
	updated, err := model.Find[models.Campaign](ctx, campaignID)
	if db.IsNotFound(err) {
		// It was deleted meanwhile, which is also why feeding it may have failed.
		return 0, nil
	}
	if feedErr != nil {
		return 0, feedErr
	}

	if err != nil || updated.Status != models.CampaignSending {
		return 0, err
	}
	if updated.HoldReason != nil {
		return idleInterval, nil
	}
	due, err := model.Related[models.CampaignRecipient](&updated, "recipients").
		WhereEq("status", models.RecipientQueued).
		Where("next_attempt_at", "<=", date.Now(ctx)).
		Exists(ctx)
	if err != nil {
		return 0, err
	}
	if !due && updated.TestEndsAt != nil && updated.WinnerVariantID == nil {
		// Picking the winner starts feeding again.
		return 0, nil
	}
	if !due {
		return idleInterval, nil
	}

	return feedInterval, nil
}
