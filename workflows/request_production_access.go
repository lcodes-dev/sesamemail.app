package workflows

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/internal/aws"
	"app/models"
)

// RequestProductionAccess files a production access request for a region, then checks AWS's review with a
// growing backoff until it's decided.
type RequestProductionAccess struct {
	ConnectionRegionID uuid.UUID `json:"connection_region_id"`
	CredentialVersion  int32     `json:"credential_version"`
	// Request is nil to only watch a review that's already open, such as one ConnectAws found.
	Request *aws.ProductionAccessRequest `json:"request"`
}

func (RequestProductionAccess) WorkflowName() string { return "region.production_access" }

func (r RequestProductionAccess) Key() string {
	return fmt.Sprintf("region.production_access.%s.v%d", r.ConnectionRegionID, r.CredentialVersion)
}

func (r RequestProductionAccess) Handle(run *workflow.Run) error {
	throttled := workflow.Tries(aws.ThrottledStepTries)

	if err := run.Do("request", r.request, throttled); err != nil {
		return err
	}

	for attempt := 0; ; attempt++ {
		if err := run.Sleep(backoff(attempt)); err != nil {
			return err
		}
		decided, err := run.Step(fmt.Sprintf("check %d", attempt), r.check, throttled)
		if err != nil || decided {
			return err
		}
	}
}

func (r RequestProductionAccess) Failed(ctx context.Context, _ error) error {
	region, err := model.Find[models.ConnectionRegion](ctx, r.ConnectionRegionID)
	if err != nil {
		return ignoreNotFound(err)
	}
	connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)
	if err != nil || connection.CredentialVersion != r.CredentialVersion || region.Status != models.RegionReview {
		return err
	}

	return model.Update(ctx, &region, db.Values{"status": models.RegionSandbox, "pa_review_status": aws.ReviewFailed})
}

func (r RequestProductionAccess) request(ctx context.Context) error {
	if r.Request == nil {
		return nil
	}
	region, connection, driver, err := r.load(ctx)
	if err != nil {
		return err
	}

	return aws.StepError(driver.RequestProductionAccess(ctx, connection.Target(region.Region), *r.Request))
}

// check reports whether AWS has decided the review.
func (r RequestProductionAccess) check(ctx context.Context) (bool, error) {
	region, connection, driver, err := r.load(ctx)
	if err != nil {
		return false, err
	}
	account, err := driver.Account(ctx, connection.Target(region.Region))
	if err != nil {
		return false, aws.StepError(err)
	}

	decided := account.ProductionAccess || account.Review != nil && account.Review.Status != aws.ReviewPending
	values := db.Values{
		"status":           models.RegionReview,
		"pa_case_id":       nil,
		"pa_review_status": nil,
		"max_24h":          account.Max24h,
		"max_rate":         account.MaxRate,
		"sent_24h":         account.Sent24h,
		"quota_checked_at": date.Now(ctx),
	}
	if decided {
		values["status"] = models.RegionStatusOf(account)
	}
	if review := account.Review; review != nil {
		values["pa_case_id"], values["pa_review_status"] = review.CaseID, review.Status
	}

	return decided, model.Update(ctx, &region, values)
}

func (r RequestProductionAccess) load(ctx context.Context) (models.ConnectionRegion, models.AwsConnection, aws.Driver, error) {
	return loadRegion(ctx, r.ConnectionRegionID, r.CredentialVersion)
}
