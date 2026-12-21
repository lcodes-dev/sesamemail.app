package dashboard

import (
	"cmp"
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"app/billing"
	"app/models"
	"app/onboarding"
)

// Needs is what the overview's Needs you list is worked out from. The sidebar counts the same list on every page.
type Needs struct {
	Connection           *models.AwsConnection `json:"connection"`
	Regions              []regionCard          `json:"regions"`
	Problems             []string              `json:"problems"`
	Identities           []models.Identity     `json:"identities"`
	Inboxes              []models.InboxSummary `json:"inboxes"`
	AIDrafts             []models.AIDraft      `json:"ai_drafts"`
	FirstRun             bool                  `json:"first_run"`
	HasTemplates         bool                  `json:"has_templates"`
	HasKeys              bool                  `json:"has_keys"`
	Billing              *billing.Summary      `json:"billing"`
	Paused               *string               `json:"paused"`
	CanResume            bool                  `json:"can_resume"`
	PermissionsOutdated  bool                  `json:"permissions_outdated"`
	UpdatePermissionsURL *string               `json:"update_permissions_url"`
}

func NeedsOf(ctx context.Context, workspace *models.Workspace) (*Needs, error) {
	needs := &Needs{}
	var err error
	if needs.Connection, err = models.ConnectionOf(ctx, workspace); err != nil {
		return nil, err
	}
	if needs.CanResume, err = auth.Can(ctx, models.ManageAwsConnection(workspace)); err != nil {
		return nil, err
	}
	if workspace.SendingStatus == models.Paused {
		needs.Paused = cmp.Or(workspace.StatusNote, new(""))
	}
	regions := []models.ConnectionRegion{}
	if needs.Connection != nil {
		if regions, err = needs.Connection.SortedRegions(ctx); err != nil {
			return nil, err
		}
		needs.PermissionsOutdated = needs.Connection.StackID != nil && needs.Connection.PermissionsOutdated()
	}
	needs.Regions, needs.Problems = cards(regions), wiringProblems(regions)
	if needs.CanResume {
		if needs.UpdatePermissionsURL, err = onboarding.UpdatePermissionsURL(ctx, needs.Connection); err != nil {
			return nil, err
		}
	}
	if needs.Identities, err = model.Related[models.Identity](workspace, "identities").OrderBy("created_at").Get(ctx); err != nil {
		return nil, err
	}
	if needs.Inboxes, err = models.InboxSummariesOf(ctx, workspace.ID); err != nil {
		return nil, err
	}
	if needs.AIDrafts, err = models.AIDraftsOf(ctx, workspace.ID); err != nil {
		return nil, err
	}
	hasEvents, err := model.Related[models.EmailEvent](workspace, "email_events").Exists(ctx)
	if err != nil {
		return nil, err
	}
	needs.FirstRun = !hasEvents
	if needs.HasTemplates, err = model.Related[models.Template](workspace, "templates").Exists(ctx); err != nil {
		return nil, err
	}
	if needs.HasKeys, err = model.Related[models.ApiKey](workspace, "api_keys").WhereNull("revoked_at").Exists(ctx); err != nil {
		return nil, err
	}
	if needs.Billing, err = billing.SummaryOf(ctx, workspace); err != nil {
		return nil, err
	}

	return needs, nil
}
