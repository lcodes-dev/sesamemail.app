package actions

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/aws"
	"app/models"
	"app/services"
)

// SuppressAddress adds an address to the workspace's list and copies it to every wired AWS region.
func SuppressAddress(ctx context.Context, workspace *models.Workspace, email string, reason models.SuppressionReason, source string, origin models.Origin) error {
	if err := models.Suppress(ctx, workspace.ID, email, reason, source, origin); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, PushSuppression{WorkspaceID: workspace.ID, Email: strings.ToLower(email), Reason: reason})

	return err
}

// UnsuppressAddress removes an address from the workspace's list and lifts it from every wired AWS region.
func UnsuppressAddress(ctx context.Context, workspace *models.Workspace, suppression *models.Suppression) error {
	if err := model.Delete(ctx, suppression); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, RemoveSuppression{WorkspaceID: workspace.ID, Email: suppression.Email})

	return err
}

// PushSuppression copies a workspace suppression to every wired AWS region.
type PushSuppression struct {
	WorkspaceID uuid.UUID                `json:"workspace_id"`
	Email       string                   `json:"email"`
	Reason      models.SuppressionReason `json:"reason"`
}

func (PushSuppression) JobName() string { return "push_suppression" }

func (PushSuppression) JobOptions() queue.Options {
	return queue.Options{Queue: "default", Tries: 3, Backoff: []time.Duration{time.Minute}, Timeout: time.Minute}
}

func (j PushSuppression) Handle(ctx context.Context) error {
	return PushSuppressionToRegions(ctx, j.WorkspaceID, j.Email, j.Reason)
}

// PushSuppressionToRegions copies one suppression to every wired AWS region of the workspace's connection.
func PushSuppressionToRegions(ctx context.Context, workspaceID uuid.UUID, email string, reason models.SuppressionReason) error {
	email = strings.ToLower(strings.TrimSpace(email))

	return forEachReadyRegion(ctx, workspaceID, func(region *models.ConnectionRegion, driver aws.Driver) error {
		return driver.Suppress(ctx, region.Target(), email, sesSuppressionReason(reason))
	})
}

// RemoveSuppression lifts a workspace suppression from every wired AWS region.
type RemoveSuppression struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Email       string    `json:"email"`
}

func (RemoveSuppression) JobName() string { return "remove_suppression" }

func (RemoveSuppression) JobOptions() queue.Options {
	return queue.Options{Queue: "default", Tries: 3, Backoff: []time.Duration{time.Minute}, Timeout: time.Minute}
}

func (j RemoveSuppression) Handle(ctx context.Context) error {
	return RemoveSuppressionFromRegions(ctx, j.WorkspaceID, j.Email)
}

// RemoveSuppressionFromRegions lifts one address from every wired AWS region of the workspace's connection.
func RemoveSuppressionFromRegions(ctx context.Context, workspaceID uuid.UUID, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))

	return forEachReadyRegion(ctx, workspaceID, func(region *models.ConnectionRegion, driver aws.Driver) error {
		return driver.Unsuppress(ctx, region.Target(), email)
	})
}

// SyncSuppressions reconciles a workspace's suppression list with every wired AWS region.
type SyncSuppressions struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
}

func (SyncSuppressions) JobName() string { return "sync_suppressions" }

func (SyncSuppressions) JobOptions() queue.Options {
	return queue.Options{Queue: "default", Tries: 2, Backoff: []time.Duration{time.Minute}, Timeout: time.Minute}
}

func (j SyncSuppressions) Handle(ctx context.Context) error {
	return SyncWorkspaceSuppressions(ctx, j.WorkspaceID)
}

// SyncWorkspaceSuppressions reconciles the workspace's list with each wired AWS region: remote addresses missing
// locally are added, and local addresses missing in any listed region are pushed.
func SyncWorkspaceSuppressions(ctx context.Context, workspaceID uuid.UUID) error {
	_, regions, err := readyRegions(ctx, workspaceID)
	if err != nil || len(regions) == 0 {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	suppressions, err := model.Query[models.Suppression]().WhereEq("workspace_id", workspaceID).Get(ctx)
	if err != nil {
		return err
	}
	local := make(map[string]models.Suppression, len(suppressions))
	for _, suppression := range suppressions {
		local[strings.ToLower(suppression.Email)] = suppression
	}

	remoteByRegion := make(map[uuid.UUID]map[string]bool, len(regions))
	var errs []error
	for i := range regions {
		region := &regions[i]
		remote, err := driver.AccountSuppressions(ctx, region.Target())
		if err != nil {
			errs = append(errs, regionErrors(ctx, region, err)...)
			continue
		}
		remoteEmails := make(map[string]bool, len(remote))
		source := "ses:" + region.Region
		detail := "Synced from AWS SES (" + region.Region + ")"
		for _, address := range remote {
			email := strings.ToLower(strings.TrimSpace(address.Email))
			if email == "" {
				continue
			}
			remoteEmails[email] = true
			if _, known := local[email]; known {
				continue
			}
			reason := models.Bounced
			if strings.EqualFold(address.Reason, "COMPLAINT") {
				reason = models.Complained
			}
			if err := models.Suppress(ctx, workspaceID, email, reason, source, models.Origin{Detail: &detail}); err != nil {
				return err
			}
			local[email] = models.Suppression{WorkspaceID: workspaceID, Email: email, Reason: reason}
		}
		remoteByRegion[region.ID] = remoteEmails
	}

	emails := slices.Sorted(maps.Keys(local))
	for i := range regions {
		region := &regions[i]
		remoteEmails, listed := remoteByRegion[region.ID]
		if !listed {
			continue
		}
		var pushErr error
		for _, email := range emails {
			if remoteEmails[email] {
				continue
			}
			if pushErr = driver.Suppress(ctx, region.Target(), email, sesSuppressionReason(local[email].Reason)); pushErr != nil {
				break
			}
		}
		if pushErr != nil {
			errs = append(errs, regionErrors(ctx, region, pushErr)...)
			continue
		}
		if err := model.Update(ctx, region, db.Values{
			"suppressions_synced_at": date.Now(ctx),
			"suppression_sync_error": nil,
		}); err != nil {
			return err
		}
	}

	return errors.Join(errs...)
}

// SyncAllSuppressions reconciles every workspace with wired regions, for the hourly schedule.
func SyncAllSuppressions(ctx context.Context) error {
	workspaceIDs, err := model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		WhereEq("wiring_status", models.WiringReady).
		Distinct().
		Pluck[uuid.UUID](ctx, "workspace_id")
	if err != nil || len(workspaceIDs) == 0 {
		return err
	}
	for _, workspaceID := range workspaceIDs {
		if err := SyncWorkspaceSuppressions(ctx, workspaceID); err != nil {
			slog.WarnContext(ctx, "couldn't sync suppressions with AWS SES", "workspace", workspaceID, "error", err)
		}
	}

	return nil
}

func forEachReadyRegion(ctx context.Context, workspaceID uuid.UUID, fn func(region *models.ConnectionRegion, driver aws.Driver) error) error {
	_, regions, err := readyRegions(ctx, workspaceID)
	if err != nil || len(regions) == 0 {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	var errs []error
	for i := range regions {
		region := &regions[i]
		if err := fn(region, driver); err != nil {
			errs = append(errs, regionErrors(ctx, region, err)...)
			continue
		}
		if err := clearSyncError(ctx, region); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func readyRegions(ctx context.Context, workspaceID uuid.UUID) (*models.AwsConnection, []models.ConnectionRegion, error) {
	connection, err := models.ConnectionOf(ctx, &models.Workspace{ID: workspaceID})
	if err != nil || connection == nil {
		return connection, nil, err
	}
	regions, err := connection.SortedRegions(ctx)
	if err != nil {
		return connection, nil, err
	}
	ready := make([]models.ConnectionRegion, 0, len(regions))
	for _, region := range regions {
		if region.WiringStatus == models.WiringReady {
			ready = append(ready, region)
		}
	}

	return connection, ready, nil
}

func sesSuppressionReason(reason models.SuppressionReason) string {
	if reason == models.Complained {
		return "COMPLAINT"
	}

	return "BOUNCE"
}

func isAccessDenied(err error) bool {
	_, denied := errors.AsType[*aws.AccessDenied](err)

	return denied
}

func regionErrors(ctx context.Context, region *models.ConnectionRegion, err error) []error {
	var errs []error
	if recordErr := recordSyncError(ctx, region, err); recordErr != nil {
		errs = append(errs, recordErr)
	}
	if !isAccessDenied(err) {
		errs = append(errs, err)
	}

	return errs
}

func recordSyncError(ctx context.Context, region *models.ConnectionRegion, err error) error {
	return model.Update(ctx, region, db.Values{"suppression_sync_error": err.Error()})
}

func clearSyncError(ctx context.Context, region *models.ConnectionRegion) error {
	if region.SuppressionSyncError == nil {
		return nil
	}

	return model.Update(ctx, region, db.Values{"suppression_sync_error": nil})
}
