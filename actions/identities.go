package actions

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/internal/aws"
	"app/models"
	"app/services"
	"app/workflows"
)

// AddIdentity adds a domain or an email address in one of the workspace's regions and starts verifying it.
func AddIdentity(ctx context.Context, user *models.User, workspace *models.Workspace, kind models.IdentityKind, name, region string) (models.Identity, error) {
	return addIdentity(ctx, user, workspace, kind, name, region, false)
}

// Receive receives a verified domain's email at its in. sub-domain, which verifies like any domain.
func Receive(ctx context.Context, user *models.User, workspace *models.Workspace, domain *models.Identity) (models.Identity, error) {
	name := models.ReceivingFor(domain.Name)
	identity, err := models.TakenIdentity(ctx, domain.AwsConnectionID, domain.Region, name)
	switch {
	case err == nil && identity.WorkspaceID == workspace.ID && identity.Receiving:
	case err == nil || db.IsNotFound(err):
		if identity, err = addIdentity(ctx, user, workspace, models.DomainIdentity, name, domain.Region, true); err != nil {
			return identity, err
		}
	default:
		return identity, err
	}

	enable := workflows.EnableReceiving{IdentityID: identity.ID}
	_, err = workflow.StartOnce(ctx, enable.Key(), enable)

	return identity, err
}

func addIdentity(ctx context.Context, user *models.User, workspace *models.Workspace, kind models.IdentityKind, name, region string, receiving bool) (models.Identity, error) {
	connectionRegion, err := workspace.Regions().WhereEq("region", region).First(ctx)
	if err != nil {
		return models.Identity{}, err
	}

	existing, err := models.TakenIdentity(ctx, connectionRegion.AwsConnectionID, region, name)
	switch {
	case err == nil:
		return models.Identity{}, taken(existing.WorkspaceID == workspace.ID, name, region)
	case !db.IsNotFound(err):
		return models.Identity{}, err
	}

	ses, err := services.From(ctx).AWS()
	if err != nil {
		return models.Identity{}, err
	}
	found, err := ses.EmailIdentity(ctx, aws.Target{Connection: connectionRegion.AwsConnectionID, Region: region}, name)
	if err != nil {
		return models.Identity{}, err
	}

	deadline, err := models.VerifyDeadline(ctx)
	if err != nil {
		return models.Identity{}, err
	}
	identity := models.Identity{
		WorkspaceID:        workspace.ID,
		ConnectionRegionID: connectionRegion.ID,
		AwsConnectionID:    connectionRegion.AwsConnectionID,
		Region:             region,
		Kind:               kind,
		Name:               name,
		Imported:           found != nil,
		Receiving:          receiving,
		Status:             models.IdentityPending,
		VerifyDeadlineAt:   deadline,
	}
	if err := model.Create(ctx, &identity); err != nil {
		return identity, err
	}

	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      "identity.added",
		WorkspaceID: &workspace.ID,
		TargetType:  "identity",
		TargetID:    identity.ID.String(),
		Summary:     map[string]any{"name": name, "kind": kind, "region": region},
	}.Record(ctx)
	if err != nil {
		return identity, err
	}

	return identity, Verify(ctx, &identity)
}

func taken(ours bool, name, region string) error {
	message := fmt.Sprintf("%s is already in use by another workspace in %s.", name, region)
	if ours {
		message = fmt.Sprintf("%s is already added in %s.", name, region)
	}
	return Invalid("name", message)
}

// Verify starts the identity's verification run, unless one is already going.
func Verify(ctx context.Context, identity *models.Identity) error {
	_, err := startVerifying(ctx, identity)

	return err
}

// RestartVerification gives a failed or stalled identity a fresh deadline and checks it from the start.
func RestartVerification(ctx context.Context, identity *models.Identity) error {
	deadline, err := models.VerifyDeadline(ctx)
	if err != nil {
		return err
	}
	err = model.Update(ctx, identity, db.Values{
		"status":             models.IdentityPending,
		"last_error":         nil,
		"check_attempts":     0,
		"next_check_at":      nil,
		"verify_deadline_at": deadline,
	})
	if err != nil {
		return err
	}

	return Verify(ctx, identity)
}

// ResendVerification sends a fresh verification link. SES can't resend one, but creating the identity again
// sends a new link. An imported identity is only checked again.
func ResendVerification(ctx context.Context, identity *models.Identity) error {
	if err := DeleteFromSES(ctx, identity); err != nil {
		return err
	}

	started, err := startVerifying(ctx, identity)
	if err != nil {
		return err
	}
	if started.Outcome == workflow.StartedExisting {
		if _, err := workflow.Cancel(ctx, started.ID, "resending the verification email"); err != nil {
			return err
		}
	}

	return RestartVerification(ctx, identity)
}

// DeleteFromSES removes the identity from SES, unless it was imported: that one isn't Sesame's to delete.
func DeleteFromSES(ctx context.Context, identity *models.Identity) error {
	if identity.Imported {
		return nil
	}
	ses, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	return ses.DeleteEmailIdentity(ctx, identity.Target(), identity.Name)
}

func startVerifying(ctx context.Context, identity *models.Identity) (workflow.Started, error) {
	verify := workflows.VerifyIdentity{IdentityID: identity.ID}

	return workflow.ClaimToken(workflows.CheckNow(identity.ID)).StartOnce(ctx, verify.Key(), verify)
}
