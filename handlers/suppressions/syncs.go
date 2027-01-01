package suppressions

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/aws"
	"app/models"
	"app/services"
)

type Syncs struct{}

func (Syncs) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if connection == nil {
		inertia.Flash(r, "toast", "Connect AWS to sync suppressions with SES.")

		return web.RedirectRoute("suppressions.index", "workspace", &workspace)
	}
	if err := actions.SyncWorkspaceSuppressions(r, workspace.ID); err != nil {
		inertia.Flash(r, "toast", "Sesame synced what it could. Some regions need attention.")
	} else {
		inertia.Flash(r, "toast", "Synced suppressions with AWS SES.")
	}

	return web.RedirectRoute("suppressions.index", "workspace", &workspace)
}

type syncRegion struct {
	Region          string     `json:"region"`
	SyncedAt        *time.Time `json:"synced_at"`
	SyncError       *string    `json:"sync_error"`
	PermissionError bool       `json:"permission_error"`
	RemoteCount     *int       `json:"remote_count"`
}

func syncStatuses(ctx context.Context, connection *models.AwsConnection, regions []models.ConnectionRegion) ([]syncRegion, error) {
	statuses := []syncRegion{}
	if connection == nil {
		return statuses, nil
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	for _, region := range regions {
		if region.WiringStatus != models.WiringReady {
			continue
		}
		status := syncRegion{
			Region:          region.Region,
			SyncedAt:        region.SuppressionsSyncedAt,
			SyncError:       region.SuppressionSyncError,
			PermissionError: suppressionPermissionError(region.SuppressionSyncError),
		}
		addresses, listErr := driver.AccountSuppressions(ctx, region.Target())
		if listErr != nil {
			message := listErr.Error()
			status.SyncError = &message
			if _, denied := errors.AsType[*aws.AccessDenied](listErr); denied {
				status.PermissionError = true
			}
		} else {
			count := len(addresses)
			status.RemoteCount = &count
		}
		statuses = append(statuses, status)
	}

	return statuses, nil
}

func regionsHavePermissionError(regions []models.ConnectionRegion) bool {
	for _, region := range regions {
		if region.WiringStatus == models.WiringReady && suppressionPermissionError(region.SuppressionSyncError) {
			return true
		}
	}

	return false
}

func suppressionPermissionError(message *string) bool {
	return message != nil && strings.Contains(strings.ToLower(*message), "access denied")
}
