// Package guardrails stops tenants whose sending puts the shared AWS account at risk.
package guardrails

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/models"
	"app/services"
	"app/services/aws"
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
	appliesToByo, err := models.Policy[bool](ctx, "guardrail.applies_to_byo")
	if err != nil {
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
		sending := workspace.SendingStatus == models.Sandbox || workspace.SendingStatus == models.Active
		if !sending || workspace.Mode == models.Byo && !appliesToByo {
			continue
		}
		note := fmt.Sprintf("Auto-paused %s · %s", today, reason)
		if err := actions.ChangeTenantStatus(ctx, &workspace, models.Paused, &note, nil); err != nil {
			return err
		}
	}

	return nil
}

// SyncTenantStatuses reads what AWS itself set on each SES tenant, least recently checked first, until the
// control plane is busy.
func SyncTenantStatuses(ctx context.Context) error {
	ses, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	regions, err := model.Query[models.WorkspaceRegion]().
		WhereNotNull("ses_tenant_arn").
		With("connection_region").
		OrderBy("updated_at").
		Get(ctx)
	if err != nil {
		return err
	}

	for _, region := range regions {
		status, err := ses.TenantStatus(ctx, region.ConnectionRegion.Target(), *region.SesTenantARN)
		if _, throttled := errors.AsType[*aws.ThrottledError](err); throttled {
			return nil
		} else if err != nil {
			return err
		}
		err = model.Update(ctx, &region, db.Values{"ses_tenant_aws_status": status.AWS, "updated_at": date.Now(ctx)})
		if err != nil {
			return err
		}
	}

	return nil
}

func percent(rate float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", rate*100), ".0") + "%"
}
