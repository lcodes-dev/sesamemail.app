package actions

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/models"
	"app/workflows"
)

// ConnectAws clears the setup log and starts checking the connection's credentials.
func ConnectAws(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection, regions []string, discover bool) error {
	provisioning, err := model.Related[models.WorkspaceRegion](workspace, "regions").Get(ctx)
	if err != nil {
		return err
	}
	if err := models.ClearSteps(ctx, connection.StepSubjects(provisioning)...); err != nil {
		return err
	}

	connect := workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           regions,
		Discover:          discover,
	}
	_, err = workflow.StartOnce(ctx, connect.Key(), connect)

	return err
}
