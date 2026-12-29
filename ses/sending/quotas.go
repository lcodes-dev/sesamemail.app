package sending

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/task"
	"go.laravel.com/urls"

	"app/aws"
	"app/mails"
	"app/models"
	"app/notifications"
	"app/services"
)

// RefreshQuotas reads each region's sending quota back from SES, so what people see and the quota check before a send
// keep up with what was sent. A region AWS moved out of the sandbox outside Sesame is marked as in production, and a
// production access review is settled once AWS decides it. Failed connections are skipped: their calls would fail.
func RefreshQuotas(ctx context.Context) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	usable := model.Query[models.AwsConnection]().WhereNe("status", models.ConnectionFailed).Select("id")
	regions, err := model.Query[models.ConnectionRegion]().Scope(models.ActiveRegions).WhereIn("aws_connection_id", usable).Get(ctx)
	if err != nil {
		return err
	}

	return task.Each(ctx, regions, 8, func(ctx context.Context, region models.ConnectionRegion) error {
		if err := refreshRegion(ctx, driver, &region); err != nil {
			slog.WarnContext(ctx, "couldn't refresh a region's sending quota", "region", region.ID, "error", err)
		}

		return nil
	})
}

func refreshRegion(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion) error {
	account, err := driver.Account(ctx, region.Target())
	if err != nil {
		return err
	}
	values := db.Values{
		"sending_enabled":    account.SendingEnabled,
		"enforcement_status": account.EnforcementStatus,
		"max_24h":            account.Max24h,
		"max_rate":           account.MaxRate,
		"sent_24h":           account.Sent24h,
		"quota_checked_at":   date.Now(ctx),
	}
	reviewing := region.Status == models.RegionReview
	// A review settles once AWS decides it. Until AWS shows the request, the region stays in review.
	if reviewing && account.Review != nil {
		values["status"] = models.RegionStatusOf(account)
		values["pa_case_id"], values["pa_review_status"] = account.Review.CaseID, account.Review.Status
	}
	if account.ProductionAccess {
		values["status"] = models.RegionProduction
	}
	waiting := reviewing && (values["status"] == nil || values["status"] == models.RegionReview) && region.PaRemindedAt == nil && region.PaRequestedAt != nil &&
		date.Now(ctx).Sub(*region.PaRequestedAt) >= remindAfter
	if waiting {
		values["pa_reminded_at"] = date.Now(ctx)
	}
	if err := model.Update(ctx, region, values); err != nil {
		return err
	}

	switch {
	case reviewing && region.Status == models.RegionProduction:
		return tellRequester(ctx, region, func(workspace models.Workspace, url string) notification.Notification[*models.User] {
			return notifications.ProductionAccessGranted{Mail: mails.ProductionAccessGranted{
				Workspace: workspace.Name, Region: region.Region, URL: url,
				Max24h: number(region.Max24h), MaxRate: number(region.MaxRate),
			}}
		})
	case reviewing && region.PaReviewStatus != nil && *region.PaReviewStatus == aws.ReviewDenied:
		return tellRequester(ctx, region, func(workspace models.Workspace, url string) notification.Notification[*models.User] {
			return notifications.ProductionAccessDeclined{Mail: mails.ProductionAccessDeclined{
				Workspace: workspace.Name, Region: region.Region, CaseID: deref(region.PaCaseID), URL: url,
			}}
		})
	case waiting:
		return tellRequester(ctx, region, func(workspace models.Workspace, url string) notification.Notification[*models.User] {
			if region.PaCaseID != nil {
				url = aws.SupportCaseURL(*region.PaCaseID)
			}

			return notifications.ProductionAccessWaiting{Mail: mails.ProductionAccessWaiting{
				Workspace: workspace.Name, Region: region.Region, CaseID: deref(region.PaCaseID),
				Contact: cmp.Or(deref(region.PaContact), "the AWS account's email address"), URL: url,
			}}
		})
	}

	return nil
}

// remindAfter is how long AWS may take before Sesame suggests looking for a question it asked: it usually answers
// within a day.
const remindAfter = 72 * time.Hour

// tellRequester sends the person who asked for the region's production access what AWS decided, or the workspace's
// owners when that person is gone.
func tellRequester(ctx context.Context, region *models.ConnectionRegion, build func(models.Workspace, string) notification.Notification[*models.User]) error {
	workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
	if err != nil {
		return err
	}
	url, err := urls.Route(ctx, "settings.aws", "workspace", workspace.Slug)
	if err != nil {
		return err
	}
	n := build(workspace, url)
	if region.PaRequestedBy != nil {
		requester, err := model.Find[models.User](ctx, *region.PaRequestedBy)
		switch {
		case err == nil:
			return notification.Queue(ctx, n, &requester)
		case !db.IsNotFound(err):
			return err
		}
	}

	return notifications.TellOwners(ctx, &workspace, n)
}

func number(n float64) string {
	return message.NewPrinter(language.English).Sprintf("%.0f", n)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
