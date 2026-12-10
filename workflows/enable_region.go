package workflows

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/models"
	"app/services"
)

// EnableRegion turns on one more region of a connected account: it reads the SES account there, then wires it.
// Each region has its own run, so adding two regions back to back sets up both.
type EnableRegion struct {
	ConnectionID      uuid.UUID `json:"connection_id"`
	CredentialVersion int32     `json:"credential_version"`
	Region            string    `json:"region"`
}

func (EnableRegion) WorkflowName() string { return "aws.enable_region" }

func (e EnableRegion) Key() string {
	return fmt.Sprintf("aws.enable_region.%s.%s.v%d", e.ConnectionID, e.Region, e.CredentialVersion)
}

func (e EnableRegion) Handle(run *workflow.Run) error {
	if err := run.Do("read account "+e.Region, e.readAccount, workflow.Tries(aws.ThrottledStepTries)); err != nil {
		return err
	}
	regionID, err := run.Step("find region", e.findRegion)
	if err != nil {
		return err
	}
	wire := WireRegion{ConnectionRegionID: regionID, CredentialVersion: e.CredentialVersion}
	if err := run.Do("wire", func(ctx context.Context) error { return startOnce(ctx, wire) }); err != nil {
		return err
	}

	return run.Do("watch review", func(ctx context.Context) error {
		return watchReviews(ctx, []uuid.UUID{regionID}, e.CredentialVersion)
	})
}

// Failed shows why on the region when it got as far as having one; the setup log names the failed call either way.
func (e EnableRegion) Failed(ctx context.Context, err error) error {
	connection, findErr := model.Find[models.AwsConnection](ctx, e.ConnectionID)
	if findErr != nil || connection.CredentialVersion != e.CredentialVersion {
		return ignoreNotFound(findErr)
	}
	_, updateErr := connection.Regions().WhereEq("region", e.Region).WhereNe("wiring_status", models.WiringReady).
		Update(ctx, db.Values{"wiring_status": models.WiringFailed, "wiring_error": failureMessage(err)})

	return updateErr
}

func (e EnableRegion) readAccount(ctx context.Context) error {
	connection, err := models.CurrentConnection(ctx, e.ConnectionID, e.CredentialVersion)
	if err != nil {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	return readSesAccount(ctx, &connection, driver, e.Region)
}

func (e EnableRegion) findRegion(ctx context.Context) (uuid.UUID, error) {
	connection, err := models.CurrentConnection(ctx, e.ConnectionID, e.CredentialVersion)
	if err != nil {
		return uuid.UUID{}, err
	}
	region, err := connection.Regions().WhereEq("region", e.Region).First(ctx)

	return region.ID, err
}
