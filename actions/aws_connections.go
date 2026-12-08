package actions

import (
	"context"

	"go.laravel.com/workflow"

	"app/models"
	"app/workflows"
)

// ConnectAws clears the setup log and starts checking the connection's credentials.
func ConnectAws(ctx context.Context, connection *models.AwsConnection, regions []string, discover bool) error {
	if err := models.ClearSteps(ctx, connection.Subject()); err != nil {
		return err
	}

	connect := workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           regions,
		Discover:          discover,
	}
	_, err := workflow.StartOnce(ctx, connect.Key(), connect)

	return err
}
