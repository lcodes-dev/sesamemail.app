package actions

import (
	"context"
	"slices"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/model"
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

// AwsCredentials are how Sesame reaches the workspace's AWS account.
type AwsCredentials struct {
	Method          models.CredentialMode
	RoleARN         string
	AccessKeyID     string
	SecretAccessKey string
}

// SaveAwsConnection stores the workspace's credentials, replacing any it had. The new credential version makes
// runs of the old credentials stop.
func SaveAwsConnection(ctx context.Context, workspace *models.Workspace, form AwsCredentials, externalID string) (models.AwsConnection, error) {
	if _, err := model.Query[models.Workspace]().WhereEq("id", workspace.ID).LockForUpdate().First(ctx); err != nil {
		return models.AwsConnection{}, err
	}
	existing, err := models.ConnectionOf(ctx, workspace)
	if err != nil {
		return models.AwsConnection{}, err
	}

	connection := models.AwsConnection{WorkspaceID: workspace.ID}
	if existing != nil {
		connection = *existing
		// The account stays until the new credentials are checked, so the check can tell an account change.
		connection.CredentialVersion++
		connection.LastError = nil
	}
	connection.CredentialMode = form.Method
	connection.Status = models.ConnectionPending
	connection.RoleARN, connection.ExternalID, connection.ExternalIDDigest = nil, nil, nil
	connection.AccessKeyID, connection.SecretAccessKey, connection.CredentialsSavedAt = nil, nil, nil
	switch form.Method {
	case models.AssumeRole:
		if form.RoleARN != "" {
			connection.RoleARN = &form.RoleARN
		}
		connection.ExternalID = new(crypt.NewEncrypted(externalID))
		connection.ExternalIDDigest = new(models.ExternalIDDigest(externalID))
		connection.CredentialsSavedAt = new(date.Now(ctx))
	case models.StaticKeys:
		connection.AccessKeyID = &form.AccessKeyID
		connection.SecretAccessKey = new(crypt.NewEncrypted(form.SecretAccessKey))
		connection.CredentialsSavedAt = new(date.Now(ctx))
	}
	if existing != nil {
		err = model.Save(ctx, &connection)
	} else {
		err = model.Create(ctx, &connection)
	}

	return connection, err
}

// RegionsNotConnected is the regions Sesame offers that the connection doesn't send from yet.
func RegionsNotConnected(ctx context.Context, connected []models.ConnectionRegion) []string {
	available := []string{}
	for _, offered := range services.From(ctx).Sesame.OfferedRegions() {
		if !slices.ContainsFunc(connected, func(region models.ConnectionRegion) bool { return region.Region == offered }) {
			available = append(available, offered)
		}
	}

	return available
}
