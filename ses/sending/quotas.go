package sending

import (
	"context"
	"log/slog"
	"sync"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/aws"
	"app/models"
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
	regions, err := model.Query[models.ConnectionRegion]().WhereNull("archived_at").WhereIn("aws_connection_id", usable).Get(ctx)
	if err != nil {
		return err
	}

	limit := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, region := range regions {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			if err := refreshRegion(ctx, driver, &region); err != nil {
				slog.WarnContext(ctx, "couldn't refresh a region's sending quota", "region", region.ID, "error", err)
			}
		})
	}
	wg.Wait()

	return nil
}

func refreshRegion(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion) error {
	connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)
	if err != nil {
		return err
	}
	account, err := driver.Account(ctx, connection.Target(region.Region))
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
	// A review settles once AWS decides it. Until AWS shows the request, the region stays in review.
	if region.Status == models.RegionReview && account.Review != nil {
		values["status"] = models.RegionStatusOf(account)
		values["pa_case_id"], values["pa_review_status"] = account.Review.CaseID, account.Review.Status
	}
	if account.ProductionAccess {
		values["status"] = models.RegionProduction
	}

	return model.Update(ctx, region, values)
}
