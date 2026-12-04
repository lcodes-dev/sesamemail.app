package actions

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

type FirstAdmin struct {
	Name      string
	Email     string
	Password  string
	Workspace string
}

// CompleteSetup creates the platform owner, and their workspace unless this is a SaaS install. It returns nil
// when someone else finished setup first.
func CompleteSetup(ctx context.Context, admin FirstAdmin) (*models.User, error) {
	var user *models.User

	err := cache.Lock("setup", 30*time.Second).BlockRun(ctx, 10*time.Second, func(ctx context.Context) error {
		done, err := model.Query[models.User]().Exists(ctx)
		if err != nil || done {
			return err
		}

		return db.Transaction(ctx, func(ctx context.Context) error {
			user, err = createAdmin(ctx, admin)
			return err
		})
	})

	return user, err
}

// CompleteSetupFromEnv runs setup with ADMIN_EMAIL and ADMIN_PASSWORD, for installs without a browser at hand.
func CompleteSetupFromEnv(ctx context.Context) (*models.User, error) {
	sesame := services.From(ctx).Sesame
	if sesame.AdminEmail == "" || sesame.AdminPassword == "" {
		return nil, nil
	}

	name, _, _ := strings.Cut(sesame.AdminEmail, "@")

	return CompleteSetup(ctx, FirstAdmin{
		Name:      name,
		Email:     sesame.AdminEmail,
		Password:  sesame.AdminPassword,
		Workspace: sesame.AdminWorkspace,
	})
}

func createAdmin(ctx context.Context, admin FirstAdmin) (*models.User, error) {
	password, err := hash.Make(ctx, admin.Password)
	if err != nil {
		return nil, err
	}

	user := models.User{
		Name:            admin.Name,
		Email:           strings.ToLower(admin.Email),
		Password:        password,
		PlatformRole:    new(models.PlatformOwner),
		EmailVerifiedAt: new(date.Now(ctx)),
	}
	if err := model.Create(ctx, &user); err != nil {
		return nil, err
	}

	audit := models.Audit{ActorType: models.ActorUser, ActorID: &user.ID, Action: "setup.completed"}

	if sesame := services.From(ctx).Sesame; !sesame.SaasEnabled {
		name := admin.Workspace
		if name == "" {
			name = admin.Name
		}

		slug, err := models.UniqueSlug(ctx, name)
		if err != nil {
			return nil, err
		}

		workspace := models.Workspace{
			Slug:          slug,
			Name:          name,
			Mode:          models.Byo,
			SendingStatus: models.Active,
			HomeRegion:    sesame.AwsRegion,
		}
		if err := model.Create(ctx, &workspace); err != nil {
			return nil, err
		}

		membership := models.Membership{
			WorkspaceID: workspace.ID,
			UserID:      user.ID,
			Role:        models.Owner,
			Status:      models.MembershipActive,
		}
		if err := model.Create(ctx, &membership); err != nil {
			return nil, err
		}

		audit.WorkspaceID = &workspace.ID
		audit.TargetType, audit.TargetID = "workspace", workspace.ID.String()
	}

	_, err = audit.Record(ctx)

	return &user, err
}

// SetupPending reports whether nobody has an account yet. Setup from ADMIN_EMAIL happens here, on the first visit,
// since there is no hook that runs once the app has booted.
func SetupPending(ctx context.Context) (bool, error) {
	done, err := model.Query[models.User]().Exists(ctx)
	if err != nil || done {
		return false, err
	}

	admin, err := CompleteSetupFromEnv(ctx)

	return admin == nil, err
}
