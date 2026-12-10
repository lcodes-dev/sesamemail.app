package actions

import (
	"context"

	"go.laravel.com/workflow"

	"app/models"
	"app/services"
	"app/workflows"
)

// ConnectAws clears the setup log, checks the connection's credentials and sets up the given regions; with none,
// it finds the regions the account already uses.
func ConnectAws(ctx context.Context, connection *models.AwsConnection, regions []string) error {
	discover := len(regions) == 0
	if discover {
		regions = services.From(ctx).Sesame.OfferedRegions()
	}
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

// EnableRegion turns on one more region of a connection without touching the regions it already has.
func EnableRegion(ctx context.Context, connection *models.AwsConnection, region string) error {
	enable := workflows.EnableRegion{ConnectionID: connection.ID, CredentialVersion: connection.CredentialVersion, Region: region}
	_, err := workflow.StartOnce(ctx, enable.Key(), enable)

	return err
}
