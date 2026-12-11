// Package notifications tells a workspace's owners and admins when Sesame stops something on their behalf.
package notifications

import (
	"context"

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
