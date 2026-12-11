// Package notifications tells a workspace's owners and admins when Sesame stops something on their behalf.
package notifications

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/urls"
	"uuid"

	"app/mails"
	"app/models"
)

// SendingPaused is a workspace that Sesame stopped sending for, such as after its bounce rate crossed a guardrail.
type SendingPaused struct {
	Workspace string
	Note      string
	URL       string
}

func (n SendingPaused) Messages(*models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.SendingPaused{Workspace: n.Workspace, Note: n.Note, URL: n.URL}}, nil
}

// CampaignPaused is a campaign that Sesame paused, with the reason it gives on the campaign's page.
type CampaignPaused struct {
	Workspace string
	Campaign  string
	Reason    string
	URL       string
}

func (n CampaignPaused) Messages(*models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.CampaignPaused{Workspace: n.Workspace, Campaign: n.Campaign, Reason: n.Reason, URL: n.URL}}, nil
}

// ConnectionNeedsAttention is an AWS connection Sesame can no longer fully use, such as a queue it may not read.
type ConnectionNeedsAttention struct {
	Workspace string
	Problem   string
	URL       string
}

func (n ConnectionNeedsAttention) Messages(*models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.ConnectionNeedsAttention{Workspace: n.Workspace, Problem: n.Problem, URL: n.URL}}, nil
}

// TrialEnding is a workspace whose free trial ends in two days while it has no plan.
type TrialEnding struct {
	Workspace string
	URL       string
}

func (n TrialEnding) Messages(*models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.TrialEnding{Workspace: n.Workspace, URL: n.URL}}, nil
}

// IdentityVerificationFailed is a domain or address SES did not verify, with the reason the identity's page gives.
type IdentityVerificationFailed struct {
	Workspace string
	Identity  string
	Reason    string
	URL       string
}

func (n IdentityVerificationFailed) Messages(*models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.IdentityVerificationFailed{
		Workspace: n.Workspace, Identity: n.Identity, Reason: n.Reason, URL: n.URL,
	}}, nil
}

// FailVerification marks the identity failed with the reason and tells its workspace's owners and admins.
func FailVerification(ctx context.Context, identity *models.Identity, reason string) error {
	workspace, err := model.Find[models.Workspace](ctx, identity.WorkspaceID)
	if err != nil {
		return err
	}
	page, err := urls.Route(ctx, "identities.show", "workspace", workspace.Slug, "identity", identity.ID.String())
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, identity, db.Values{
			"status":        models.IdentityFailed,
			"last_error":    reason,
			"next_check_at": nil,
		}); err != nil {
			return err
		}

		return TellManagers(ctx, &workspace, IdentityVerificationFailed{
			Workspace: workspace.Name, Identity: identity.Name, Reason: reason, URL: page,
		})
	})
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

	return TellManagers(ctx, &workspace, ConnectionNeedsAttention{Workspace: workspace.Name, Problem: problem, URL: settings})
}

// TellOwners queues the notification for the workspace's active owners, who alone see billing.
func TellOwners(ctx context.Context, workspace *models.Workspace, n notification.Notification[*models.User]) error {
	owners, err := models.MembersWithRoles(ctx, workspace, models.Owner)
	if err != nil || len(owners) == 0 {
		return err
	}

	return notification.QueueAll(ctx, n, owners)
}

// TellManagers queues the notification for the workspace's active owners and admins. Inside a transaction it is
// queued once the transaction commits, so a change that rolls back tells nobody.
func TellManagers(ctx context.Context, workspace *models.Workspace, n notification.Notification[*models.User]) error {
	managers, err := models.MembersWithRoles(ctx, workspace, models.Owner, models.Admin)
	if err != nil || len(managers) == 0 {
		return err
	}

	return notification.QueueAll(ctx, n, managers)
}

// WorkspaceURL is the workspace's overview, where a paused workspace or campaign shows why.
func WorkspaceURL(ctx context.Context, workspace *models.Workspace) (string, error) {
	return urls.Route(ctx, "dashboard.show", "workspace", workspace.Slug)
}
