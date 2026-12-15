package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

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
	emails.AssertQueued(func(_ mails.VerifyEmail, email mail.QueuedEmail) bool { return email.HasTo(user.Email) })
	link := must(url.Parse(emails.Queued[mails.VerifyEmail]()[0].Mailable.URL))

	as := client.ActingAs(&user)
	as.Get("/verify-email").AssertOK().AssertInertia("auth/VerifyEmail")
	as.Get(link.RequestURI()).AssertRedirect("/overview")

	if must(model.Find[models.User](ctx, user.ID)).EmailVerifiedAt == nil {
		t.Error("the email isn't verified")
	}
	client.AssertDatabaseHas("audit_logs", map[string]any{"action": "user.signed_up"})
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

func TestANewWorkspaceWaitsForAConfirmedEmail(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User, func(u *models.User) { u.EmailVerifiedAt = nil })
	as := client.ActingAs(&user)

	as.Get("/workspaces/create").AssertRedirect("/verify-email")
	as.Post("/workspaces", url.Values{"name": {"Acme"}, "home_region": {"eu-west-1"}}).AssertRedirect("/verify-email")
	client.AssertDatabaseCount("workspaces", 0)
}

func TestPeopleCreateAWorkspaceAndGoOnToConnectAWS(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.Get("/overview").AssertOK().AssertInertia("NoWorkspace")
	as.Get("/workspaces/create").AssertOK().AssertProp("regions", []string{"eu-west-1", "us-east-1"})

	form := url.Values{"name": {"Acme"}, "home_region": {"us-east-1"}}
	as.Post("/workspaces", form).AssertRedirect("/w/acme/aws-connections/create")

	ctx := client.Context()
	workspace := must(model.Query[models.Workspace]().WhereEq("slug", "acme").First(ctx))
	if workspace.HomeRegion != "us-east-1" {
		t.Errorf("home region = %s", workspace.HomeRegion)
	}
	if role := must(models.RoleOf(ctx, workspace.ID, user.ID)); role != models.Owner {
		t.Errorf("role = %q", role)
	}

	as.Post("/workspaces", form)
	if count := must(models.WorkspacesOf(&user).Count(ctx)); count != 2 {
		t.Errorf("workspaces = %d; want 2", count)
	}
}

func TestTheHomeRegionIsOneSesameSendsFrom(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Post("/workspaces", url.Values{"name": {"Acme"}, "home_region": {"mars-north-1"}}).
		AssertInvalid("home_region")
}

func TestSelfHostedSesameCreatesNoWorkspaces(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/workspaces/create").AssertNotFound()
}
