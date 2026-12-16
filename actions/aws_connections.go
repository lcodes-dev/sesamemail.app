package actions

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/billing"
	"app/models"
	"app/notifications"
	"app/services"
	"app/workflows"
)

// ConnectAws clears the setup log, checks the connection's credentials and sets up the given regions; with none,
// it sets up the workspace's home region (the region the user chose). Additional regions are enabled on demand.
func ConnectAws(ctx context.Context, connection *models.AwsConnection, regions []string) error {
	if len(regions) == 0 {
		workspace, err := model.Find[models.Workspace](ctx, connection.WorkspaceID)
		if err != nil {
			return err
		}
		regions = []string{workspace.HomeRegion}
	}
	if err := models.ClearSteps(ctx, connection.Subject()); err != nil {
		return err
	}

	connect := workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           regions,
		Discover:          false,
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

	return notifications.TellOwners(ctx, &workspace, notifications.ConnectionNeedsAttention{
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

// DisconnectAws unsubscribes Sesame's SNS webhooks for the connection (best effort), pauses any active or
// scheduled campaigns, removes the connection so another AWS account can be connected, and records an audit entry.
// The customer's SES identities, S3 bucket, configuration sets, and SNS topics in AWS are left untouched.
func DisconnectAws(ctx context.Context, connection *models.AwsConnection, actor *models.User) error {
	regions, err := model.Query[models.ConnectionRegion]().
		WhereEq("aws_connection_id", connection.ID).
		Scope(models.ActiveRegions).
		Get(ctx)
	if err != nil {
		return err
	}
	if driver, err := services.From(ctx).AWS(); err == nil {
		for i := range regions {
			unsubscribeRegion(ctx, driver, &regions[i])
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if connection.WorkspaceID != uuid.Nil() {
			pauseValues := db.Values{
				"status":       models.CampaignPaused,
				"pause_reason": "AWS account disconnected",
			}
			if actor != nil {
				pauseValues["paused_by"] = actor.ID
			}
			if _, err := model.Query[models.Campaign]().
				WhereEq("workspace_id", connection.WorkspaceID).
				WhereIn("status", []models.CampaignStatus{models.CampaignSending, models.CampaignScheduled}).
				Update(ctx, pauseValues); err != nil {
				return err
			}
		}
		if err := model.Delete(ctx, connection); err != nil {
			return err
		}
		wsID := connection.WorkspaceID
		audit := models.Audit{
			ActorType:   models.ActorUser,
			Action:      "aws_connection.disconnected",
			WorkspaceID: &wsID,
			Summary:     map[string]any{"account_id": connection.AccountID},
		}
		if actor != nil {
			audit.ActorID = &actor.ID
		}
		_, err := audit.Record(ctx)

		return err
	})
}

const lapsedSubscriptionGrace = 30 * 24 * time.Hour

// UnsubscribeLapsedWorkspaces unsubscribes SNS webhooks for workspaces whose trial or subscription has been
// expired past lapsedSubscriptionGrace, so churned accounts stop waking the app. Renewing re-subscribes them.
func UnsubscribeLapsedWorkspaces(ctx context.Context) error {
	if !billing.Enabled(ctx) {
		return nil
	}
	workspaceIDs, err := model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		WhereGroup(func(q *model.Builder[models.ConnectionRegion]) *model.Builder[models.ConnectionRegion] {
			return q.WhereEq("wiring_status", models.WiringReady).OrWhereEq("receiving_status", models.WiringReady)
		}).
		Distinct().
		Pluck[uuid.UUID](ctx, "workspace_id")
	if err != nil || len(workspaceIDs) == 0 {
		return err
	}

	driver, _ := services.From(ctx).AWS()
	now := date.Now(ctx)
	for _, workspaceID := range workspaceIDs {
		workspace, err := model.Find[models.Workspace](ctx, workspaceID)
		if db.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		lapsed, err := isPastLapsedGrace(ctx, &workspace, now)
		if err != nil || !lapsed {
			continue
		}
		regions, err := model.Query[models.ConnectionRegion]().
			WhereEq("workspace_id", workspace.ID).
			Scope(models.ActiveRegions).
			Get(ctx)
		if err != nil {
			return err
		}
		for i := range regions {
			region := &regions[i]
			if driver != nil {
				unsubscribeRegion(ctx, driver, region)
			}
			values := db.Values{"wiring_status": models.WiringPending, "subscription_arn": nil}
			if region.ReceivingStatus != nil && *region.ReceivingStatus == models.WiringReady {
				values["receiving_status"] = models.WiringPending
			}
			if err := model.Update(ctx, region, values); err != nil {
				return err
			}
		}
	}

	return nil
}

// ResubscribeActiveWorkspaces re-wires regions that were previously unsubscribed after a subscription lapsed
// once the workspace can send again.
func ResubscribeActiveWorkspaces(ctx context.Context) error {
	if !billing.Enabled(ctx) {
		return nil
	}
	regions, err := model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		WhereEq("wiring_status", models.WiringPending).
		WhereNotNull("topic_arn").
		WhereNull("subscription_arn").
		Get(ctx)
	if err != nil || len(regions) == 0 {
		return err
	}

	for i := range regions {
		region := &regions[i]
		workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
		if db.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		gate, err := billing.GateOf(ctx, &workspace)
		if err != nil || !gate.CanSend() {
			continue
		}
		connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)
		if db.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		wire := workflows.WireRegion{ConnectionRegionID: region.ID, CredentialVersion: connection.CredentialVersion}
		if _, err := workflow.StartOnce(ctx, wire.Key(), wire); err != nil {
			return err
		}
		if gate.Has(models.Mailboxes) && region.ReceivingStatus != nil && *region.ReceivingStatus == models.WiringPending {
			if err := RetryReceiving(ctx, &connection); err != nil {
				return err
			}
		}
	}

	return nil
}

func isPastLapsedGrace(ctx context.Context, workspace *models.Workspace, now time.Time) (bool, error) {
	gate, err := billing.GateOf(ctx, workspace)
	if err != nil || gate.CanSend() {
		return false, err
	}
	sub, err := models.SubscriptionOf(ctx, workspace.ID)
	if err != nil {
		return false, err
	}
	var endedAt time.Time
	switch {
	case sub != nil && sub.CurrentPeriodEnd != nil:
		endedAt = *sub.CurrentPeriodEnd
	case sub != nil:
		endedAt = sub.UpdatedAt
	case workspace.TrialEndsAt != nil:
		endedAt = *workspace.TrialEndsAt
	default:
		return false, nil
	}

	return now.Sub(endedAt) >= lapsedSubscriptionGrace, nil
}

func unsubscribeRegion(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion) {
	if region.SubscriptionARN == nil || !strings.HasPrefix(*region.SubscriptionARN, "arn:") {
		return
	}
	if err := driver.Unsubscribe(ctx, region.Target(), *region.SubscriptionARN); err != nil {
		slog.WarnContext(ctx, "couldn't unsubscribe SNS webhook", "region", region.ID, "error", err)
	}
}
