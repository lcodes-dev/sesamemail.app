// Package notifications tells a workspace's owners when Sesame stops something on their behalf.
package notifications

import (
	"context"

	"go.laravel.com/notification"
	"go.laravel.com/urls"

	"app/mails"
	"app/models"
)

// SendingPaused is a workspace that Sesame stopped sending for, such as after its bounce rate crossed a guardrail.
type SendingPaused mails.SendingPaused

func (n SendingPaused) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.SendingPaused(n)}, nil
}

// CampaignPaused is a campaign that Sesame paused, with the reason it gives on the campaign's page.
type CampaignPaused mails.CampaignPaused

func (n CampaignPaused) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.CampaignPaused(n)}, nil
}

// ConnectionNeedsAttention is an AWS connection Sesame can no longer fully use, such as received mail it may not read.
type ConnectionNeedsAttention mails.ConnectionNeedsAttention

func (n ConnectionNeedsAttention) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.ConnectionNeedsAttention(n)}, nil
}

// TrialEnding is a workspace whose free trial ends in two days while it has no plan.
type TrialEnding mails.TrialEnding

func (n TrialEnding) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.TrialEnding(n)}, nil
}

// IdentityVerificationFailed is a domain or address SES did not verify, with the reason the identity's page gives.
type IdentityVerificationFailed mails.IdentityVerificationFailed

func (n IdentityVerificationFailed) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.IdentityVerificationFailed(n)}, nil
}

// TellOwners queues the notification for the workspace's active owners. Inside a transaction it is queued once
// the transaction commits, so a change that rolls back tells nobody.
func TellOwners(ctx context.Context, workspace *models.Workspace, n notification.Notification[*models.User]) error {
	owners, err := models.MembersWithRoles(ctx, workspace, models.Owner)
	if err != nil || len(owners) == 0 {
		return err
	}

	return notification.QueueAll(ctx, n, owners)
}

// WorkspaceURL is the workspace's overview, where a paused workspace or campaign shows why.
func WorkspaceURL(ctx context.Context, workspace *models.Workspace) (string, error) {
	return urls.Route(ctx, "dashboard.show", "workspace", workspace.Slug)
}

// ProductionAccessGranted is a region AWS took out of the sandbox, told to whoever asked.
type ProductionAccessGranted struct{ Mail mails.ProductionAccessGranted }

func (n ProductionAccessGranted) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: n.Mail}, nil
}

// ProductionAccessDeclined is a region AWS kept in the sandbox, told to whoever asked.
type ProductionAccessDeclined struct {
	Mail mails.ProductionAccessDeclined
}

func (n ProductionAccessDeclined) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: n.Mail}, nil
}

// ProductionAccessWaiting is a request AWS still hasn't decided after three days, usually because it asked a
// question nobody saw.
type ProductionAccessWaiting struct{ Mail mails.ProductionAccessWaiting }

func (n ProductionAccessWaiting) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: n.Mail}, nil
}

// Notice is anything else the owners should know: what happened, and the page to act on it.
type Notice mails.Notice

func (n Notice) Messages(context.Context, *models.User) (notification.Messages, error) {
	return notification.Messages{Mail: mails.Notice(n)}, nil
}
