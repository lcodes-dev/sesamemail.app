package actions

import (
	"context"

	"go.laravel.com/model"

	"app/models"
)

// OpenWorkspace opens a workspace with the user as its owner.
func OpenWorkspace(ctx context.Context, owner *models.User, name, homeRegion string) (models.Workspace, error) {
	slug, err := models.UniqueSlug(ctx, name)
	if err != nil {
		return models.Workspace{}, err
	}

	workspace := models.Workspace{Slug: slug, Name: name, SendingStatus: models.Active, HomeRegion: homeRegion}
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
}
