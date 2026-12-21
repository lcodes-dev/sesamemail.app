package workflows

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/models"
)

// RequestProductionAccess files a production access request for a region. The regions.refresh_quotas task reads
// AWS's review afterwards, as it reads every region's account, and settles the region once AWS decides.
type RequestProductionAccess struct {
	ConnectionRegionID uuid.UUID                    `json:"connection_region_id"`
	CredentialVersion  int32                        `json:"credential_version"`
	Request            *aws.ProductionAccessRequest `json:"request"`
}

func (RequestProductionAccess) WorkflowName() string { return "region.production_access" }

func (r RequestProductionAccess) Key() string {
	return fmt.Sprintf("region.production_access.%s.v%d", r.ConnectionRegionID, r.CredentialVersion)
}

func (r RequestProductionAccess) Handle(run *workflow.Run) error {
	return run.Do("request", r.request, workflow.Tries(aws.ThrottledStepTries))
}

func (r RequestProductionAccess) Failed(ctx context.Context, _ error) error {
	region, connection, err := findRegion(ctx, r.ConnectionRegionID)
	if err != nil {
		return ignoreNotFound(err)
	}
	if connection.CredentialVersion != r.CredentialVersion || region.Status != models.RegionReview {
		return nil
	}

	return model.Update(ctx, &region, db.Values{"status": models.RegionSandbox, "pa_review_status": aws.ReviewFailed})
}

func (r RequestProductionAccess) request(ctx context.Context) error {
	region, _, driver, err := r.load(ctx)
	if err != nil {
		return err
	}
	err = driver.RequestProductionAccess(ctx, region.Target(), *r.Request)
	if errors.Is(err, aws.ErrReviewClosed) {
		return model.Update(ctx, &region, db.Values{"status": models.RegionSandbox, "pa_review_status": aws.ReviewClosed})
	}

	return stepError(err)
}

func (r RequestProductionAccess) load(ctx context.Context) (models.ConnectionRegion, models.AwsConnection, aws.Driver, error) {
	return loadRegion(ctx, r.ConnectionRegionID, r.CredentialVersion)
}
