package sending

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
	"app/notifications"
)

type week struct {
	WorkspaceID uuid.UUID
	Sent        int64
	Bounced     int64
	Complained  int64
}

// PauseUnhealthy pauses workspaces whose last 7 days bounced or complained past the guardrail. It never resumes
// them: a person does.
func PauseUnhealthy(ctx context.Context) error {
	enabled, err := models.Policy[bool](ctx, "guardrail.enabled")
	if err != nil || !enabled {
		return err
	}
	minVolume, err := models.Policy[int64](ctx, "guardrail.min_volume")
	if err != nil {
		return err
	}
	bounceLimit, err := models.Policy[float64](ctx, "guardrail.bounce_rate_pause")
	if err != nil {
		return err
	}
	complaintLimit, err := models.Policy[float64](ctx, "guardrail.complaint_rate_pause")
	if err != nil {
		return err
	}

	today := date.Of(date.Now(ctx))
	weeks, err := db.Select[week](ctx, `
		select workspace_id,
			coalesce(sum(count) filter (where metric = 'sent'), 0)::bigint as sent,
			coalesce(sum(count) filter (where metric = 'bounced'), 0)::bigint as bounced,
			coalesce(sum(count) filter (where metric = 'complained'), 0)::bigint as complained
		from usage_daily where day >= ? group by workspace_id`,
		today.AddDays(-6))
	if err != nil {
		return err
	}

	for _, week := range weeks {
		if week.Sent < minVolume {
			continue
		}
		bounceRate, complaintRate := float64(week.Bounced)/float64(week.Sent), float64(week.Complained)/float64(week.Sent)
		var reason string
		switch {
		case bounceRate >= bounceLimit:
			reason = fmt.Sprintf("bounce rate %s exceeded the %s guardrail", percent(bounceRate), percent(bounceLimit))
		case complaintRate >= complaintLimit:
			reason = fmt.Sprintf("complaint rate %s exceeded the %s guardrail", percent(complaintRate), percent(complaintLimit))
		default:
			continue
		}

		workspace, err := model.Find[models.Workspace](ctx, week.WorkspaceID)
		if err != nil {
			return err
		}
		if workspace.SendingStatus == models.Paused {
			continue
		}
		note := fmt.Sprintf("Auto-paused %s · %s", today, reason)
		if err := model.Update(ctx, &workspace, db.Values{"sending_status": models.Paused, "status_note": note}); err != nil {
			return err
		}
		_, err = models.Audit{
			ActorType:   models.ActorSystem,
			Action:      "workspace.paused",
			WorkspaceID: &workspace.ID,
			Summary:     map[string]any{"note": note},
		}.Record(ctx)
		if err != nil {
			return err
		}
		overview, err := notifications.WorkspaceURL(ctx, &workspace)
		if err != nil {
			return err
		}
		if err := notifications.TellManagers(ctx, &workspace, notifications.SendingPaused{Workspace: workspace.Name, Note: reason, URL: overview}); err != nil {
			return err
		}
	}

	return nil
}

func percent(rate float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", rate*100), ".0") + "%"
}
