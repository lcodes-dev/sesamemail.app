package actions

import (
	"cmp"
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
	// Region is the workspace's home region; it defaults to AWS_REGION.
	Region string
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

		workspace, err := OpenWorkspace(ctx, &user, name, cmp.Or(admin.Region, sesame.AwsRegion))
		if err != nil {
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

// ServerAwsAccount is the AWS account of the server's own credentials, or "" when it has none this install may use.
func ServerAwsAccount(ctx context.Context) (string, error) {
	sesame := services.From(ctx).Sesame
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return "", err
	}
	identity, err := driver.WorkloadIdentity(ctx)
	if err != nil || identity == nil || !sesame.AllowsCredentialMode(models.Workload, true) {
		return "", err
	}

	return identity.AccountID, nil
}

// ConnectServerAws connects a self-hosted workspace with the server's own AWS credentials, when it has some, so the
// owner who just set Sesame up has nothing to paste. It reports whether it did.
func ConnectServerAws(ctx context.Context, workspace *models.Workspace, user *models.User, ip string) (bool, error) {
	account, err := ServerAwsAccount(ctx)
	if err != nil || account == "" {
		return false, err
	}
	_, err = SaveAndConnectAws(ctx, workspace, user, ip, AwsCredentials{Method: models.Workload}, models.NewExternalID())

	return err == nil, err
}
