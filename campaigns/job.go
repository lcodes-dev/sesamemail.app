package campaigns

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
)

const feedInterval = time.Second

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
	var more bool
	_, err := cache.Lock("campaigns:feed:"+j.CampaignID.String(), time.Minute).Run(ctx, func(ctx context.Context) error {
		var feedErr error
		more, feedErr = FeedOne(ctx, j.CampaignID)
		return feedErr
	})
	if err != nil || !more {
		return err
	}
	_, err = queue.Delay(feedInterval).Dispatch(ctx, j)

	return err
}

// FeedOne runs one feed tick for a single campaign and reports whether it is still sending.
func FeedOne(ctx context.Context, campaignID uuid.UUID) (bool, error) {
	campaign, err := model.Find[models.Campaign](ctx, campaignID)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil || campaign.Status != models.CampaignSending {
		return false, err
	}
	if err := feedOne(ctx, &campaign); err != nil {
		return false, err
	}
	updated, err := model.Find[models.Campaign](ctx, campaignID)
	if db.IsNotFound(err) {
		return false, nil
	}

	return updated.Status == models.CampaignSending, err
}
