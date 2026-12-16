package actions

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// DefaultWorkspaceName is the workspace created automatically for a new SaaS account.
const DefaultWorkspaceName = "Default workspace"

// OpenWorkspace opens a workspace with the user as its owner.
func OpenWorkspace(ctx context.Context, owner *models.User, name, homeRegion string) (models.Workspace, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Workspace, error) {
		slug, err := models.UniqueSlug(ctx, name)
		if err != nil {
			return models.Workspace{}, err
		}

		trialEndsAt := date.Now(ctx).Add(models.Trial)
		workspace := models.Workspace{
			Slug:          slug,
			Name:          name,
			SendingStatus: models.Active,
			HomeRegion:    homeRegion,
			TrialEndsAt:   &trialEndsAt,
		}
		if err := model.Create(ctx, &workspace); err != nil {
			return workspace, err
		}

		membership := models.Membership{
			WorkspaceID: workspace.ID,
			UserID:      owner.ID,
			Role:        models.Owner,
			Status:      models.MembershipActive,
		}

		return workspace, model.Create(ctx, &membership)
	})
}
