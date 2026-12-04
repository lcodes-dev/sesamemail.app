package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

// database makes a platform owner test@example.com / password who belongs to every workspace, for trying the app
// locally.
func database(ctx context.Context) error {
	ctx = event.Muted(ctx)

	user, err := model.Query[models.User]().WhereEq("email", "test@example.com").First(ctx)
	if db.IsNotFound(err) {
		user, err = factories.User.Create(ctx, func(user *models.User) {
			user.Name = "Test User"
			user.Email = "test@example.com"
			user.PlatformRole = new(models.PlatformOwner)
		})
	}
	if err != nil {
		return err
	}

	count, err := model.Query[models.Workspace]().Count(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		_, err := factories.Workspace.Create(ctx, func(workspace *models.Workspace) {
			workspace.Name = "Acme"
			workspace.Slug = "acme"
		})
		if err != nil {
			return err
		}
	}

	workspaces, err := model.Query[models.Workspace]().Get(ctx)
	if err != nil {
		return err
	}
	for _, workspace := range workspaces {
		_, _, err := model.FirstOrCreate[models.Membership](ctx,
			db.Values{"workspace_id": workspace.ID, "user_id": user.ID},
			db.Values{"role": models.Owner, "status": models.MembershipActive},
		)
		if err != nil {
			return err
		}
	}

	return nil
}
