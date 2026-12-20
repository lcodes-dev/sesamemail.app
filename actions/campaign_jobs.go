package actions

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
)

// LaunchScheduledCampaign starts a scheduled campaign when its scheduled_at time arrives. If the campaign was
// cancelled, already started, or rescheduled to a later time, it does nothing.
type LaunchScheduledCampaign struct {
	CampaignID uuid.UUID `json:"campaign_id"`
}

func (LaunchScheduledCampaign) JobName() string { return "campaigns.launch_scheduled" }

func (LaunchScheduledCampaign) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{10 * time.Second}, Timeout: time.Minute}
}

func (j LaunchScheduledCampaign) Handle(ctx context.Context) error {
	campaign, err := model.Find[models.Campaign](ctx, j.CampaignID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if campaign.Status != models.CampaignScheduled || campaign.ScheduledAt == nil || campaign.ScheduledAt.After(date.Now(ctx)) {
		return nil
	}

	return startScheduledCampaign(ctx, &campaign)
}
