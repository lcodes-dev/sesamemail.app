package feature_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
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
	return tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))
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
	form.Set("password", "short")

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
	}))
	user, workspace := tests.Member(client, models.Owner)

	response := client.ActingAs(&user).Get("/w/" + workspace.Slug + "/aws-connections/create").AssertOK()
	regions := response.Prop[[]string]("stack.regions")
	if len(regions) != 34 {
		t.Fatalf("stack.regions count = %d, want 34", len(regions))
	}
	for _, want := range []string{"us-east-1", "eu-south-1", "af-south-1", "me-central-1", "ap-southeast-6", "mx-central-1"} {
		if !slices.Contains(regions, want) {
			t.Errorf("missing region %s in %v", want, regions)
		}
	}
}

func TestNamesCannotCarryLinks(t *testing.T) {
	client := saasClient(t)
	for _, name := range []string{
		"* * * SCAM SERVICE 24/7: https://myxa.cc/ * * *",
		"Your $3000 server rental code is ready: use MINING7 at entstars.com",
		"visit www.example",
		"ada@example.com",
		"Ada\u202eecalevoL",
		strings.Repeat("a", 81),
	} {
		form := signUpForm()
		form.Set("name", name)
		client.Post("/register", form).AssertInvalid("name")
	}
	client.AssertDatabaseCount("users", 0)

	form := signUpForm()
	form.Set("name", "J.R.R. Tolkien")
	client.Post("/register", form).AssertRedirect("/verify-email")
}

func TestEmailsToUnverifiedAddressesLeaveTheNameOut(t *testing.T) {
	client := saasClient(t)
	emails := mailtest.New(client)

	client.Post("/register", signUpForm()).AssertRedirect("/verify-email")
	client.Delete("/logout")
	client.Post("/forgot-password", url.Values{"email": {"ada@example.com"}})

	verify := emails.Queued[mails.VerifyEmail]()[0].Email
	reset := emails.Queued[mails.ResetPassword]()[0].Email
	for _, email := range []*mail.Email{verify, reset} {
		if email.To[0].Name != "" || strings.Contains(email.HTML, "Ada") || strings.Contains(email.Text, "Ada") {
			t.Errorf("%q carries the unverified name: to %v", email.Subject, email.To)
		}
	}
}

func TestVerifiedUsersAreStillGreetedByName(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	client.Create(factories.User, func(u *models.User) { u.Name = "Ada Lovelace"; u.Email = "ada@example.com" })

	client.Post("/forgot-password", url.Values{"email": {"ada@example.com"}})

	reset := emails.Queued[mails.ResetPassword]()[0].Email
	if reset.To[0].Name != "Ada Lovelace" || !strings.Contains(reset.HTML, "Hi Ada Lovelace,") {
		t.Errorf("to %v, html %s", reset.To, reset.HTML)
	}
}

func turnstileClient(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"SAAS_ENABLED":         "true",
		"TURNSTILE_SITE_KEY":   "site-key",
		"TURNSTILE_SECRET_KEY": "secret-key",
	}))
}

func TestSignUpNeedsTurnstileWhenItIsConfigured(t *testing.T) {
	client := turnstileClient(t)
	cloudflare := httpclienttest.New(client).PreventStrayRequests().
		Respond("challenges.cloudflare.com/*", httpclienttest.JSON(map[string]any{"success": false}))

	client.Get("/register").AssertProp("turnstile_site_key", "site-key")
	client.Post("/register", signUpForm()).AssertInvalid("cf-turnstile-response")

	form := signUpForm()
	form.Set("cf-turnstile-response", "forged")
	client.Post("/register", form).AssertInvalid("cf-turnstile-response")
	client.AssertDatabaseCount("users", 0)

	cloudflare.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return data["secret"] == "secret-key" && data["response"] == "forged" && data["remoteip"] == nil
	})
}

func TestAPassedTurnstileCheckSignsUp(t *testing.T) {
	client := turnstileClient(t)
	httpclienttest.New(client).PreventStrayRequests().
		Respond("challenges.cloudflare.com/*", httpclienttest.JSON(map[string]any{"success": true}))

	form := signUpForm()
	form.Set("cf-turnstile-response", "token")
	client.Post("/register", form).AssertRedirect("/verify-email")
}

func TestSignUpSkipsTurnstileWithoutKeys(t *testing.T) {
	client := saasClient(t)
	cloudflare := httpclienttest.New(client)

	client.Get("/register").AssertProp("turnstile_site_key", "")
	client.Post("/register", signUpForm()).AssertRedirect("/verify-email")
	cloudflare.AssertNothingSent()
}

func TestSignUpSkipsTurnstileWithOnlyTheSiteKey(t *testing.T) {
	assertSignUpSkipsTurnstile(t, map[string]string{"TURNSTILE_SITE_KEY": "site-key"})
}

func TestSignUpSkipsTurnstileWithOnlyTheSecretKey(t *testing.T) {
	assertSignUpSkipsTurnstile(t, map[string]string{"TURNSTILE_SECRET_KEY": "secret-key"})
}

func assertSignUpSkipsTurnstile(t *testing.T, keys map[string]string) {
	keys["SAAS_ENABLED"] = "true"
	client := tests.New(t, laraveltest.Env(keys))
	cloudflare := httpclienttest.New(client)

	client.Get("/register").AssertProp("turnstile_site_key", "")
	client.Post("/register", signUpForm()).AssertRedirect("/verify-email")
	cloudflare.AssertNothingSent()
}
