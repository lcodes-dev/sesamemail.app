package actions

import (
	"context"
	"slices"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/workflow"
	"uuid"

	"app/models"
	"app/notifications"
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

// SaveAndConnectAws saves the workspace's AWS credentials, audits the change, and starts connecting it.
func SaveAndConnectAws(ctx context.Context, workspace *models.Workspace, user *models.User, ip string, credentials AwsCredentials, externalID string) (models.AwsConnection, error) {
	connection, err := db.TransactionValue(ctx, func(ctx context.Context) (models.AwsConnection, error) {
		connection, err := SaveAwsConnection(ctx, workspace, credentials, externalID)
		if err != nil {
			return connection, err
		}
		_, err = models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &user.ID,
			Action:      "aws_connection.saved",
			WorkspaceID: &workspace.ID,
			TargetType:  "aws_connection",
			TargetID:    connection.ID.String(),
			IP:          ip,
			Summary:     map[string]any{"credential_mode": credentials.Method},
		}.Record(ctx)

		return connection, err
	})
	if err != nil {
		return connection, err
	}
	regions, err := connection.RegionNames(ctx)
	if err != nil {
		return connection, err
	}

	return connection, ConnectAws(ctx, &connection, regions)
}

// LaunchAwsStack sets the workspace's home region and creates a pending AssumeRole connection waiting for its
// CloudFormation stack to report back.
func LaunchAwsStack(ctx context.Context, workspace *models.Workspace, region, externalID string) (models.AwsConnection, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.AwsConnection, error) {
		if err := model.Update(ctx, workspace, db.Values{"home_region": region}); err != nil {
			return models.AwsConnection{}, err
		}

		return SaveAwsConnection(ctx, workspace, AwsCredentials{Method: models.AssumeRole}, externalID)
	})
}

// StartOverAwsStack resets a pending stack onboarding: a connection that never reached an account is deleted;
// one that did gets a fresh external ID so the old stack is rejected while keeping its regions and identities.
func StartOverAwsStack(ctx context.Context, workspace *models.Workspace) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		connection, err := models.ConnectionOf(ctx, workspace)
		if err != nil || connection == nil || !connection.AwaitingStack() {
			return err
		}
		if connection.AccountID == nil {
			return model.Delete(ctx, connection)
		}
		externalID := models.NewExternalID()

		return model.Update(ctx, connection, db.Values{
			"external_id":        crypt.NewEncrypted(externalID),
			"external_id_digest": models.ExternalIDDigest(externalID),
			"status":             models.ConnectionFailed,
			"last_error":         "You started over. Open the AWS console to create the stack again.",
		})
	})
}

// RetryAwsConnection resets a non-pending connection to pending, audits the retry, and starts ConnectAws again.
// It returns false when the connection is already pending.
func RetryAwsConnection(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection, user *models.User, ip string) (bool, error) {
	if connection.Status == models.ConnectionPending {
		return false, nil
	}
	regions, err := connection.RegionNames(ctx)
	if err != nil {
		return false, err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, connection, db.Values{"status": models.ConnectionPending, "last_error": nil}); err != nil {
			return err
		}
		_, err := models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &user.ID,
			Action:      "aws_connection.retested",
			WorkspaceID: &workspace.ID,
			TargetType:  "aws_connection",
			TargetID:    connection.ID.String(),
			IP:          ip,
		}.Record(ctx)

		return err
	})
	if err != nil {
		return false, err
	}

	return true, ConnectAws(ctx, connection, regions)
}

// DegradeConnection marks the connection degraded by problem and, the first time, tells its workspace's owners and
// admins.
func DegradeConnection(ctx context.Context, connectionID uuid.UUID, problem, detail string) error {
	connection, newly, err := models.DegradeConnection(ctx, connectionID, problem, detail)
	if err != nil || !newly {
		return err
	}
	workspace, err := model.Find[models.Workspace](ctx, connection.WorkspaceID)
	if err != nil {
		return err
	}
	settings, err := urls.Route(ctx, "settings.aws", "workspace", workspace.Slug)
	if err != nil {
		return err
	}

	return notifications.TellManagers(ctx, &workspace, notifications.ConnectionNeedsAttention{
		Workspace: workspace.Name, Problem: problem, URL: settings,
	})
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
