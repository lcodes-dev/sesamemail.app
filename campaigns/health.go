package campaigns

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"

	"app/models"
)

// campaignStopReason is why a running campaign must pause because its own bounces or complaints spiked, or "". The
// workspace guardrail judges a week of everything; this catches one bad list within its first few hundred emails.
func campaignStopReason(ctx context.Context, campaign *models.Campaign) (string, error) {
	if campaign.HealthStop != nil && *campaign.HealthStop == models.HealthStopOverridden {
		return "", nil
	}
	minSent, err := models.Policy[int](ctx, models.PolicyCampaignStopMinSent)
	if err != nil || campaign.Sent < minSent {
		return "", err
	}
	bounceLimit, err := models.Policy[float64](ctx, models.PolicyCampaignStopBounceRate)
	if err != nil {
		return "", err
	}
	complaintLimit, err := models.Policy[float64](ctx, models.PolicyCampaignStopComplaintRate)
	if err != nil {
		return "", err
	}

	counts, err := db.Select[struct {
		Bounced    int
		Complained int
	}](ctx, `
		select count(distinct recipient) filter (where event_type = ? and subtype = 'Permanent' and refusal is null)::bigint as bounced,
		       count(distinct recipient) filter (where event_type = ?)::bigint as complained
		from email_events where campaign_id = ? and event_type in (?, ?)`,
		models.BounceEvent, models.ComplaintEvent, campaign.ID, models.BounceEvent, models.ComplaintEvent)
	if err != nil {
		return "", err
	}
	sent := float64(campaign.Sent)
	switch bounced, complained := float64(counts[0].Bounced)/sent, float64(counts[0].Complained)/sent; {
	case bounced >= bounceLimit:
		return fmt.Sprintf("Paused: %s of this campaign's emails bounced (the limit is %s). Clean the list before resuming.",
			percent(bounced), percent(bounceLimit)), nil
	case complained >= complaintLimit:
		return fmt.Sprintf("Paused: %s of recipients marked this campaign as spam (the limit is %s).",
			percent(complained), percent(complaintLimit)), nil
	}

	return "", nil
}

func percent(rate float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", rate*100), ".0") + "%"
}
