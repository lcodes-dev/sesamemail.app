package sending

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
	"app/notifications"
)

// guardrail is the bounce and complaint rates past which Sesame pauses a workspace, once it sent enough to judge.
type guardrail struct {
	minVolume      int64
	bounceLimit    float64
	complaintLimit float64
}

// CheckWorkspace evaluates the bounce/complaint guardrail for one workspace, throttled to at most once per minute
// so bursts of webhook events don't re-query the 7-day window on every bounce.
func CheckWorkspace(ctx context.Context, workspaceID uuid.UUID) error {
	added, err := cache.Add(ctx, "guardrail:check:"+workspaceID.String(), true, time.Minute)
	if err != nil || !added {
		return err
	}
	limits, enabled, err := loadGuardrail(ctx)
	if err != nil || !enabled {
		return err
	}
	weeks, err := models.LastWeekOfSending(ctx)
	if err != nil {
		return err
	}
	for _, week := range weeks {
		if week.WorkspaceID == workspaceID {
			if reason := limits.breach(week); reason != "" {
				return pauseWorkspace(ctx, week.WorkspaceID, reason)
			}
			return nil
		}
	}

	return nil
}

// PauseUnhealthy pauses workspaces whose last 7 days bounced or complained past the guardrail. It never resumes
// them: a person does.
func PauseUnhealthy(ctx context.Context) error {
	limits, enabled, err := loadGuardrail(ctx)
	if err != nil || !enabled {
		return err
	}
	weeks, err := models.LastWeekOfSending(ctx)
	if err != nil {
		return err
	}

	for _, week := range weeks {
		if reason := limits.breach(week); reason != "" {
			if err := pauseWorkspace(ctx, week.WorkspaceID, reason); err != nil {
				return err
			}
		}
	}

	return nil
}

func loadGuardrail(ctx context.Context) (guardrail, bool, error) {
	enabled, err := models.Policy[bool](ctx, models.PolicyGuardrailEnabled)
	if err != nil || !enabled {
		return guardrail{}, false, err
	}
	var limits guardrail
	if limits.minVolume, err = models.Policy[int64](ctx, models.PolicyGuardrailMinVolume); err != nil {
		return guardrail{}, false, err
	}
	if limits.bounceLimit, err = models.Policy[float64](ctx, models.PolicyGuardrailBounceRatePause); err != nil {
		return guardrail{}, false, err
	}
	if limits.complaintLimit, err = models.Policy[float64](ctx, models.PolicyGuardrailComplaintRatePause); err != nil {
		return guardrail{}, false, err
	}

	return limits, true, nil
}

// breach is why the week crossed the guardrail, or "" when it didn't or was too small to judge.
func (g guardrail) breach(week models.WeekOfSending) string {
	switch {
	case week.Sent < g.minVolume:
		return ""
	case week.BounceRate() >= g.bounceLimit:
		return fmt.Sprintf("bounce rate %s exceeded the %s guardrail", percent(week.BounceRate()), percent(g.bounceLimit))
	case week.ComplaintRate() >= g.complaintLimit:
		return fmt.Sprintf("complaint rate %s exceeded the %s guardrail", percent(week.ComplaintRate()), percent(g.complaintLimit))
	default:
		return ""
	}
}

// pauseWorkspace pauses sending, records why in the audit log and tells the workspace's managers, all or nothing.
func pauseWorkspace(ctx context.Context, workspaceID uuid.UUID, reason string) error {
	workspace, err := model.Find[models.Workspace](ctx, workspaceID)
	if err != nil || workspace.SendingStatus == models.Paused {
		return err
	}
	overview, err := notifications.WorkspaceURL(ctx, &workspace)
	if err != nil {
		return err
	}
	note := fmt.Sprintf("Auto-paused %s · %s", date.Of(date.Now(ctx)), reason)

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, &workspace, db.Values{"sending_status": models.Paused, "status_note": note}); err != nil {
			return err
		}
		_, err := models.Audit{
			ActorType:   models.ActorSystem,
			Action:      "workspace.paused",
			WorkspaceID: &workspace.ID,
			Summary:     map[string]any{"note": note},
		}.Record(ctx)
		if err != nil {
			return err
		}

		return notifications.TellOwners(ctx, &workspace, notifications.SendingPaused{Workspace: workspace.Name, Note: reason, URL: overview})
	})
}

func percent(rate float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", rate*100), ".0") + "%"
}
