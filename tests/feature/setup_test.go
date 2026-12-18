package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func setupForm() url.Values {
	return url.Values{
		"name":                  {"Ada Lovelace"},
		"email":                 {"Ada@Example.com"},
		"password":              {"correct horse battery"},
		"password_confirmation": {"correct horse battery"},
		"workspace":             {"Acme"},
	}
}

func TestAFreshInstallSendsTheFirstVisitorToSetup(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
	client.Get("/login").AssertRedirect("/setup")
	client.Get("/setup").
		AssertOK().
		AssertInertia("Setup").
		AssertProp("region", "eu-west-1").
		AssertProp("aws_account", "123456789012")
}

func TestSetupIsGoneOnceSomeoneHasAnAccount(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Get("/setup").AssertNotFound()
	client.Post("/setup", setupForm()).AssertNotFound()
	client.AssertDatabaseCount("users", 1)
}

func TestSetupCreatesTheOwnerAndTheirWorkspaceAndConnectsTheServersAws(t *testing.T) {
	client := tests.New(t)

	client.Post("/setup", setupForm()).AssertRedirect("/w/acme/overview")

	ctx := client.Context()
	user := must(model.Query[models.User]().WhereEq("email", "ada@example.com").First(ctx))
	if user.PlatformRole == nil || *user.PlatformRole != models.PlatformOwner {
		t.Errorf("platform role = %v", user.PlatformRole)
	}

	workspace := must(model.Query[models.Workspace]().WhereEq("name", "Acme").First(ctx))
	if workspace.Slug != "acme" || workspace.HomeRegion != "eu-west-1" {
		t.Errorf("workspace = %+v", workspace)
	}
	if role := must(models.RoleOf(ctx, workspace.ID, user.ID)); role != models.Owner {
		t.Errorf("role = %q", role)
	}

	client.AssertDatabaseHas("audit_logs", map[string]any{"action": "setup.completed", "workspace_id": workspace.ID})
	client.AssertDatabaseHas("aws_connections", map[string]any{"workspace_id": workspace.ID, "credential_mode": models.Workload})

	client.ActingAs(&user).Get("/").AssertRedirect("/w/acme/overview")
}

func TestWithoutServerAwsSetupLeadsToConnectingAws(t *testing.T) {
	client := tests.New(t)
	tests.FakeAWS(client).WithoutWorkloadCredentials()
	form := setupForm()
	form.Set("region", "us-east-1")

	client.Post("/setup", form).AssertRedirect("/w/acme/aws-connections/create")

	workspace := must(model.Query[models.Workspace]().WhereEq("slug", "acme").First(client.Context()))
	if workspace.HomeRegion != "us-east-1" {
		t.Errorf("home region = %q", workspace.HomeRegion)
	}
	client.AssertDatabaseEmpty("aws_connections")
}

func TestSetupOffersOnlySesRegions(t *testing.T) {
	client := tests.New(t)
	form := setupForm()
	form.Set("region", "mars-north-1")

	client.Post("/setup", form).AssertInvalid("region")
	client.AssertDatabaseEmpty("users")
}

func TestTheWorkspaceIsNamedAfterTheOwnerWhenLeftBlank(t *testing.T) {
	client := tests.New(t)
	form := setupForm()
	form.Set("workspace", "")

	client.Post("/setup", form).AssertRedirect("/w/ada-lovelace/overview")

	client.AssertDatabaseHas("workspaces", map[string]any{"slug": "ada-lovelace"})
}

func TestSetupRequiresAConfirmedPassword(t *testing.T) {
	client := tests.New(t)
	form := setupForm()
	form.Set("password_confirmation", "something else")

	client.Post("/setup", form).AssertInvalid("password")
	client.AssertDatabaseEmpty("users")
}

func TestWithSaasSetupCreatesOnlyThePlatformOwner(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))

	client.Post("/setup", setupForm()).AssertRedirect("/overview")

	user := must(model.Query[models.User]().WhereEq("email", "ada@example.com").First(client.Context()))
	client.AssertDatabaseEmpty("workspaces")

	client.ActingAs(&user).Get("/overview").AssertRedirect("/admin")
	client.ActingAs(&user).Get("/admin").AssertOK().AssertInertia("admin/Overview")
}

func TestTheAdminConsoleIsHiddenFromWorkspaceUsers(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/admin").AssertNotFound()
}

func TestTheAdminEnvVarsCompleteSetupOnTheFirstVisit(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"ADMIN_EMAIL":     "ops@example.com",
		"ADMIN_PASSWORD":  "correct horse battery",
		"ADMIN_WORKSPACE": "Ops",
	}))

	client.Get("/login").AssertOK().AssertInertia("auth/Login")

	user := must(model.Query[models.User]().WhereEq("email", "ops@example.com").First(client.Context()))
	if user.Name != "ops" || user.PlatformRole == nil {
		t.Errorf("user = %+v", user)
	}
	client.AssertDatabaseHas("workspaces", map[string]any{"slug": "ops"})
	client.Get("/setup").AssertNotFound()
}
