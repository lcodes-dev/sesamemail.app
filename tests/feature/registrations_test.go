package feature_test

import (
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

func saasClient(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true", "SES_REGIONS": "eu-west-1,us-east-1"}))
}

func signUpForm() url.Values {
	return url.Values{"name": {"Ada Lovelace"}, "email": {"Ada@Example.com"}, "password": {"correct horse battery"}}
}

func TestPeopleSignUpAndConfirmTheirEmail(t *testing.T) {
	client := saasClient(t)
	emails := mailtest.New(client)

	client.Post("/register", signUpForm()).AssertRedirect("/verify-email")

	ctx := client.Context()
	user := must(model.Query[models.User]().WhereEq("email", "ada@example.com").First(ctx))
	if user.EmailVerifiedAt != nil || user.PlatformRole != nil {
		t.Errorf("user = %+v", user)
	}
	workspace := must(models.WorkspacesOf(&user).First(ctx))
	if workspace.Name != actions.DefaultWorkspaceName || workspace.HomeRegion != "eu-west-1" {
		t.Errorf("workspace = %+v", workspace)
	}
	if role := must(models.RoleOf(ctx, workspace.ID, user.ID)); role != models.Owner {
		t.Errorf("role = %q", role)
	}

	emails.AssertQueued(func(_ mails.VerifyEmail, email mail.QueuedEmail) bool { return email.HasTo(user.Email) })
	link := must(url.Parse(emails.Queued[mails.VerifyEmail]()[0].Mailable.URL))

	as := client.ActingAs(&user)
	as.Get("/verify-email").AssertOK().AssertInertia("auth/VerifyEmail")
	as.Get("/overview").AssertRedirect("/verify-email")
	as.Get("/w/" + workspace.Slug + "/aws-connections/create").AssertRedirect("/verify-email")
	as.Get(link.RequestURI()).AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")

	if must(model.Find[models.User](ctx, user.ID)).EmailVerifiedAt == nil {
		t.Error("the email isn't verified")
	}
	client.AssertDatabaseHas("audit_logs", map[string]any{"action": "user.signed_up", "workspace_id": workspace.ID})
}

func TestAnEmailSignsUpOnce(t *testing.T) {
	client := saasClient(t)
	client.Create(factories.User, func(u *models.User) { u.Email = "ada@example.com" })

	client.Post("/register", signUpForm()).AssertInvalid("email")
}

func TestPasswordsNeedTwelveCharacters(t *testing.T) {
	client := saasClient(t)
	form := signUpForm()
	form.Set("password", "short pass")

	client.Post("/register", form).AssertInvalid("password")
	client.AssertDatabaseCount("users", 0)
}

func TestSelfHostedSesameHasNoSignUp(t *testing.T) {
	client := tests.New(t)

	client.Get("/register").AssertNotFound()
	client.Post("/register", signUpForm()).AssertNotFound()
	client.AssertDatabaseCount("users", 0)
}

func TestUnverifiedUsersCannotOpenTheirDefaultWorkspace(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User, func(u *models.User) { u.EmailVerifiedAt = nil })
	workspace := must(actions.OpenWorkspace(client.Context(), &user, actions.DefaultWorkspaceName, "eu-west-1"))
	as := client.ActingAs(&user)

	as.Get("/overview").AssertRedirect("/verify-email")
	as.Get("/w/" + workspace.Slug + "/overview").AssertRedirect("/verify-email")
	as.Get("/w/" + workspace.Slug + "/aws-connections/create").AssertRedirect("/verify-email")
}

func TestWorkspaceCreationScreenIsRemoved(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/workspaces/create").AssertNotFound()
	client.ActingAs(&user).Post("/workspaces", url.Values{"name": {"Acme"}, "home_region": {"eu-west-1"}}).AssertNotFound()
}

func TestSelfHostedSesameHasNoWorkspaceCreationScreen(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/workspaces/create").AssertNotFound()
}

func TestDefaultOfferedRegionsIncludeAllCommercialSesRegions(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SAAS_ENABLED":        "true",
		"AWS_TEMPLATE_BUCKET": "sesame-templates",
		"SES_REGIONS":         "",
	}))
	user, workspace := tests.Member(client, models.Owner)

	response := client.ActingAs(&user).Get("/w/" + workspace.Slug + "/aws-connections/create").AssertOK()
	links := response.Prop[[]map[string]string]("stack.links")
	if len(links) != 34 {
		t.Fatalf("stack.links count = %d, want 34", len(links))
	}
	regions := make([]string, len(links))
	for i, link := range links {
		regions[i] = link["region"]
	}
	for _, want := range []string{"us-east-1", "eu-south-1", "af-south-1", "me-central-1", "ap-southeast-6", "mx-central-1"} {
		if !slices.Contains(regions, want) {
			t.Errorf("missing region %s in %v", want, regions)
		}
	}
}
