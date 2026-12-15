package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"uuid"

	"app/audience"
	"app/database/factories"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/tests"
)

var newsletterID = uuid.MustParse("0193f5a2-6c1e-7d3a-9b8e-2f4c5d6e7a81")

// newsletterClient is the hosted site with the platform's newsletter list configured and created.
func newsletterClient(t *testing.T, doubleOptIn bool) (*laraveltest.Client, models.ContactList) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SAAS_ENABLED":           "true",
		"SES_REGIONS":            "eu-west-1,us-east-1",
		"SESAME_NEWSLETTER_LIST": newsletterID.String(),
	}))
	_, workspace := tests.Member(client, models.Owner)
	list := models.ContactList{ID: newsletterID, WorkspaceID: workspace.ID, Name: "Sesame news", DoubleOptIn: doubleOptIn, FromAddress: new("news@sesamemail.app")}
	check(model.Create(client.Context(), &list))

	return client, list
}

func newsStatus(client *laraveltest.Client, list *models.ContactList, email string) models.MemberStatus {
	contact, err := model.Query[models.Contact]().WhereEq("workspace_id", list.WorkspaceID).WhereEq("email", email).First(client.Context())
	if err != nil {
		return ""
	}

	return must(audience.MemberStatusOf(client.Context(), list, contact.ID))
}

func TestGuestsSeeThePublicSite(t *testing.T) {
	client := saasClient(t)

	client.Get("/").AssertOK().AssertInertia("site/Home").
		AssertTitle("Sesame Mail: all your email, on your own AWS").
		AssertMeta("og:site_name", "Sesame Mail")
	pages := map[string]string{
		"/send": "site/Send", "/inbox": "site/Inbox", "/marketing": "site/Marketing", "/pricing": "site/Pricing",
		"/aws": "site/Aws", "/developers": "site/Developers", "/terms": "site/Terms", "/privacy": "site/Privacy",
		"/acceptable-use": "site/AcceptableUse",
	}
	for path, component := range pages {
		client.Get(path).AssertOK().AssertInertia(component).AssertProp("newsletter", false)
	}
}

func TestSignedInPeopleKeepTheirHome(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("NoWorkspace")
}

func TestSelfHostedSesameHasNoPublicSite(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
	for _, path := range []string{"/send", "/pricing", "/terms", "/privacy", "/acceptable-use"} {
		client.Get(path).AssertNotFound()
	}
	client.Post("/newsletter-subscriptions", url.Values{"email": {"ana@example.com"}}).AssertNotFound()
}

func TestTheNewsletterFormAsksForConfirmation(t *testing.T) {
	client, list := newsletterClient(t, true)
	queued := queuetest.New(client)

	client.Get("/pricing").AssertProp("newsletter", true)
	client.From("/pricing").Post("/newsletter-subscriptions", url.Values{"email": {"Ana@Example.com"}}).AssertRedirect("/pricing")

	if status := newsStatus(client, &list, "ana@example.com"); status != models.MemberPending {
		t.Errorf("status = %q", status)
	}
	queued.AssertPushed(func(job queuetest.Job[jobs.SendConfirmation]) bool { return job.Job.ListID == list.ID })
}

func TestTheNewsletterFormNeedsAnEmail(t *testing.T) {
	client, _ := newsletterClient(t, true)

	client.Post("/newsletter-subscriptions", url.Values{"email": {"not an email"}}).AssertInvalid("email")
	client.AssertDatabaseCount("contacts", 0)
}

func TestTheNewsletterFormIsOffWithoutAList(t *testing.T) {
	client := saasClient(t)

	client.Post("/newsletter-subscriptions", url.Values{"email": {"ana@example.com"}}).AssertNotFound()
}

func TestProductNewsIsOptionalAtSignUp(t *testing.T) {
	client := saasClient(t)

	client.Post("/register", signUpForm()).AssertRedirect("/verify-email")

	if must(model.Query[models.User]().WhereEq("email", "ada@example.com").First(client.Context())).MarketingConsentAt != nil {
		t.Error("ada has consent she didn't give")
	}
}

func TestConfirmingTheEmailJoinsTheNewsletter(t *testing.T) {
	client, list := newsletterClient(t, true)
	emails := mailtest.New(client)
	form := signUpForm()
	form.Set("marketing_consent", "1")
	client.Post("/register", form).AssertRedirect("/verify-email")

	user := must(model.Query[models.User]().WhereEq("email", "ada@example.com").First(client.Context()))
	if user.MarketingConsentAt == nil {
		t.Error("the consent isn't recorded")
	}
	if status := newsStatus(client, &list, "ada@example.com"); status != "" {
		t.Errorf("joined before confirming: %q", status)
	}
	link := must(url.Parse(emails.Queued[mails.VerifyEmail]()[0].Mailable.URL))
	client.ActingAs(&user).Get(link.RequestURI()).AssertRedirect("/")

	if status := newsStatus(client, &list, "ada@example.com"); status != models.MemberSubscribed {
		t.Errorf("status = %q", status)
	}
}

func TestSettingsTurnProductNewsOnAndOff(t *testing.T) {
	client, list := newsletterClient(t, true)
	user, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/settings").AssertProp("account.email", user.Email).AssertProp("account.marketing_consent_at", nil)

	settings := "/w/" + workspace.Slug + "/settings"
	as.From(settings).PutJSON("/account/email-preferences", map[string]any{"product_news": true}).AssertRedirect(settings)
	user = must(model.Find[models.User](client.Context(), user.ID))
	if user.MarketingConsentAt == nil {
		t.Fatal("consent isn't recorded")
	}
	if status := newsStatus(client, &list, user.Email); status != models.MemberSubscribed {
		t.Errorf("status = %q", status)
	}

	client.ActingAs(&user).From(settings).PutJSON("/account/email-preferences", map[string]any{"product_news": false}).AssertRedirect(settings)
	if must(model.Find[models.User](client.Context(), user.ID)).MarketingConsentAt != nil {
		t.Error("consent is still recorded")
	}
	if status := newsStatus(client, &list, user.Email); status != models.MemberUnsubscribed {
		t.Errorf("status = %q", status)
	}
}
