package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/models"
	"app/services"
	"app/services/aws"
	"app/workflows"
)

type NewTenant struct {
	Name       string
	Region     *models.ConnectionRegion
	OwnerEmail string
}

// CreateTenant starts a tenant in the sandbox with the starting quota; its owner gets an invitation.
func CreateTenant(ctx context.Context, admin *models.User, connection *models.AwsConnection, tenant NewTenant) (models.Workspace, error) {
	startingQuota, err := models.Policy[int32](ctx, "tenant.starting_quota")
	if err != nil {
		return models.Workspace{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Workspace, error) {
		slug, err := models.UniqueSlug(ctx, tenant.Name)
		if err != nil {
			return models.Workspace{}, err
		}
		workspace := models.Workspace{
			Slug:          slug,
			Name:          tenant.Name,
			Mode:          models.Tenant,
			SendingStatus: models.Sandbox,
			HomeRegion:    tenant.Region.Region,
		}
		if err := model.Create(ctx, &workspace); err != nil {
			return workspace, err
		}
		region := models.WorkspaceRegion{
			WorkspaceID:        workspace.ID,
			ConnectionRegionID: tenant.Region.ID,
			Region:             tenant.Region.Region,
			Status:             models.WorkspaceRegionProvisioning,
			DailyQuota:         &startingQuota,
		}
		if err := model.Create(ctx, &region); err != nil {
			return workspace, err
		}

		_, err = models.Audit{
			ActorType:   models.ActorPlatformAdmin,
			ActorID:     &admin.ID,
			Action:      "tenant.created",
			WorkspaceID: &workspace.ID,
			TargetType:  "workspace",
			TargetID:    workspace.ID.String(),
			Summary:     map[string]any{"name": tenant.Name, "region": tenant.Region.Region, "owner": tenant.OwnerEmail},
		}.Record(ctx)
		if err != nil {
			return workspace, err
		}

		provision := workflows.ProvisionWorkspaceRegion{WorkspaceRegionID: region.ID, CredentialVersion: connection.CredentialVersion}
		if _, err := workflow.StartOnce(ctx, provision.Key(), provision); err != nil {
			return workspace, err
		}
		_, err = Invite(ctx, &workspace, tenant.OwnerEmail, models.Owner, admin)

		return workspace, err
	})
}

// SetQuota changes a tenant region's daily quota within what the AWS account sends; any change takes it out of
// the sandbox.
func SetQuota(ctx context.Context, workspace *models.Workspace, region *models.WorkspaceRegion, quota int32) error {
	connectionRegion, err := model.Find[models.ConnectionRegion](ctx, region.ConnectionRegionID)
	if err != nil {
		return err
	}
	if float64(quota) > connectionRegion.Max24h {
		return Invalid("quota", fmt.Sprintf("The AWS account only sends %v a day in %s.", connectionRegion.Max24h, region.Region))
	}

	if err := model.Update(ctx, region, db.Values{"daily_quota": quota}); err != nil {
		return err
	}
	if workspace.SendingStatus == models.Sandbox {
		return model.Update(ctx, workspace, db.Values{"sending_status": models.Active})
	}

	return nil
}

type LimitAsk struct {
	Region         string
	RequestedQuota int32
	UseCase        string
}

// RequestLimit records a tenant's ask for a higher quota. Leaving the sandbox always needs a person; a later
// increase up to tenant.max_quota_without_review doesn't.
func RequestLimit(ctx context.Context, user *models.User, workspace *models.Workspace, ask LimitAsk) (models.LimitRequest, error) {
	var request models.LimitRequest
	region, err := model.Related[models.WorkspaceRegion](workspace, "regions").WhereEq("region", ask.Region).First(ctx)
	if db.IsNotFound(err) {
		return request, Invalid("region", ask.Region+" isn't a region of this workspace.")
	} else if err != nil {
		return request, err
	}
	pending, err := model.Related[models.LimitRequest](workspace, "limit_requests").
		WhereEq("region", ask.Region).
		WhereEq("status", models.RequestPending).
		Exists(ctx)
	if err != nil {
		return request, err
	}
	if pending {
		return request, Invalid("region", "There's already a request under review for "+ask.Region+".")
	}
	var currentQuota int32
	if region.DailyQuota != nil {
		currentQuota = *region.DailyQuota
	}
	if ask.RequestedQuota <= currentQuota {
		return request, Invalid("requested_quota", fmt.Sprintf("Ask for more than today's %d a day.", currentQuota))
	}
	kind := models.Increase
	if workspace.SendingStatus == models.Sandbox {
		kind = models.LeaveSandbox
	}

	request = models.LimitRequest{
		WorkspaceID:    workspace.ID,
		Region:         ask.Region,
		Kind:           kind,
		CurrentQuota:   currentQuota,
		RequestedQuota: ask.RequestedQuota,
		UseCase:        ask.UseCase,
		Status:         models.RequestPending,
		CreatedBy:      &user.ID,
	}
	if err := model.Create(ctx, &request); err != nil {
		return request, err
	}
	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      "limit_request.created",
		WorkspaceID: &workspace.ID,
		TargetType:  "limit_request",
		TargetID:    request.ID.String(),
		Summary:     map[string]any{"region": ask.Region, "requested_quota": ask.RequestedQuota},
	}.Record(ctx)
	if err != nil {
		return request, err
	}

	maxWithoutReview, err := models.Policy[int32](ctx, "tenant.max_quota_without_review")
	if err != nil {
		return request, err
	}
	connectionRegion, err := model.Find[models.ConnectionRegion](ctx, region.ConnectionRegionID)
	if err != nil {
		return request, err
	}
	if kind == models.Increase && ask.RequestedQuota <= maxWithoutReview && float64(ask.RequestedQuota) <= connectionRegion.Max24h {
		err = DecideLimit(ctx, &request, nil, Decision{Approve: true, Quota: ask.RequestedQuota})
	}

	return request, err
}

// Decision approves a limit request with Quota, or denies it.
type Decision struct {
	Approve bool
	Quota   int32
	Note    *string
}

// DecideLimit decides a pending request; admin is nil when it was approved automatically.
func DecideLimit(ctx context.Context, request *models.LimitRequest, admin *models.User, decision Decision) error {
	if request.Status != models.RequestPending {
		return Invalid("decision", request.Reference()+" was already decided.")
	}
	workspace, err := model.Find[models.Workspace](ctx, request.WorkspaceID)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		status := models.RequestDenied
		if decision.Approve {
			region, err := model.Related[models.WorkspaceRegion](&workspace, "regions").WhereEq("region", request.Region).First(ctx)
			if err != nil {
				return err
			}
			if err := SetQuota(ctx, &workspace, &region, decision.Quota); err != nil {
				return err
			}
			status = models.RequestApproved
		}

		actorType, actorID := actorOf(admin)
		err := model.Update(ctx, request, db.Values{
			"status":        status,
			"decided_by":    actorID,
			"decided_at":    date.Now(ctx),
			"decision_note": decision.Note,
		})
		if err != nil {
			return err
		}
		_, err = models.Audit{
			ActorType:   actorType,
			ActorID:     actorID,
			Action:      "limit_request.decided",
			WorkspaceID: &workspace.ID,
			TargetType:  "limit_request",
			TargetID:    request.ID.String(),
			Summary:     map[string]any{"status": status, "note": decision.Note},
		}.Record(ctx)

		return err
	})
}

// ChangeTenantStatus pauses, suspends or resumes a workspace. Pausing or suspending also stops its SES tenants;
// resuming reinstates them even while AWS findings are open, because a person decided to. admin is nil when the
// system changes it.
func ChangeTenantStatus(ctx context.Context, workspace *models.Workspace, status models.SendingStatus, note *string, admin *models.User) error {
	sending := aws.SendingReinstated
	if status == models.Paused || status == models.Suspended {
		sending = aws.SendingDisabled
	}
	ses, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	regions, err := model.Related[models.WorkspaceRegion](workspace, "regions").
		WhereNotNull("ses_tenant_arn").
		With("connection_region").
		Get(ctx)
	if err != nil {
		return err
	}
	for _, region := range regions {
		if err := ses.SetTenantSending(ctx, region.ConnectionRegion.Target(), *region.SesTenantARN, sending); err != nil {
			return err
		}
	}

	from := workspace.SendingStatus
	if err := model.Update(ctx, workspace, db.Values{"sending_status": status, "status_note": note}); err != nil {
		return err
	}

	actorType, actorID := actorOf(admin)
	_, err = models.Audit{
		ActorType:   actorType,
		ActorID:     actorID,
		Action:      "tenant.status_changed",
		WorkspaceID: &workspace.ID,
		TargetType:  "workspace",
		TargetID:    workspace.ID.String(),
		Summary:     map[string]any{"from": from, "to": status, "note": note},
	}.Record(ctx)

	return err
}

func actorOf(admin *models.User) (models.ActorType, *uuid.UUID) {
	if admin == nil {
		return models.ActorSystem, nil
	}

	return models.ActorPlatformAdmin, &admin.ID
}
