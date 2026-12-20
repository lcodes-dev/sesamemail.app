package feature_test

import (
	"encoding/xml"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/str"

	"app/database/factories"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/tests"
)

// platformWorkspace is a workspace a platform owner belongs to, where Sesame keeps its own newsletter.
func platformWorkspace(client *laraveltest.Client) models.Workspace {
	owner, workspace := tests.Member(client, models.Owner)
	check(model.Update(client.Context(), &owner, db.Values{"platform_role": models.PlatformOwner}))

	return workspace
}

// newsletterClient is the hosted site with a platform workspace and its newsletter list.
func newsletterClient(t *testing.T, doubleOptIn bool) (*laraveltest.Client, models.ContactList) {
	client := saasClient(t)
	workspace := platformWorkspace(client)
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "Sesame Mail Newsletter", DoubleOptIn: doubleOptIn, FromAddress: new("news@sesamemail.app")}
	check(model.Create(client.Context(), &list))

	return client, list
}

func newsStatus(client *laraveltest.Client, list *models.ContactList, email string) models.MemberStatus {
	contact, err := model.Query[models.Contact]().WhereEq("workspace_id", list.WorkspaceID).WhereEq("email", email).First(client.Context())
	if err != nil {
		return ""
	}

	return must(models.MemberStatusOf(client.Context(), list, contact.ID))
}

func TestGuestsSeeThePublicSite(t *testing.T) {
	client := saasClient(t)

	client.Get("/").AssertOK().AssertInertia("site/Home").
		AssertTitle("Sesame Mail: all your email, on your own AWS").
		AssertMeta("og:site_name", "Sesame Mail")
	pages := map[string]string{
		"/send": "site/Send", "/inbox": "site/Inbox", "/marketing": "site/Marketing", "/pricing": "site/Pricing",
		"/aws": "site/Aws", "/developers": "site/Developers", "/terms": "site/Terms", "/privacy": "site/Privacy",
		"/self-hosting": "site/SelfHosting",
	}
	for path, component := range pages {
		client.Get(path).AssertOK().AssertInertia(component).AssertProp("newsletter", false)
	}
}

func TestSignedInPeopleSeeTheSiteAndFindTheAppAtOverview(t *testing.T) {
	client := saasClient(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("site/Home")
	client.ActingAs(&user).Get("/overview").AssertOK().AssertInertia("NoWorkspace")
	client.ActingAs(&user).Get("/login").AssertRedirect("/overview")
	client.ActingAs(&user).Get("/register").AssertRedirect("/overview")
}

func TestSelfHostedSesameHasNoPublicSite(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
	for _, path := range []string{"/send", "/pricing", "/terms", "/privacy", "/self-hosting"} {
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

func TestTheNewsletterFormIsOffWithoutAPlatformWorkspace(t *testing.T) {
	client := saasClient(t)
	tests.Member(client, models.Owner)

	client.Get("/").AssertProp("newsletter", false)
	client.Post("/newsletter-subscriptions", url.Values{"email": {"ana@example.com"}}).AssertNotFound()
	client.AssertDatabaseCount("contact_lists", 0)
}

func TestTheNewsletterListIsMadeOnceWhenFirstNeeded(t *testing.T) {
	client := saasClient(t)
	queuetest.New(client)
	workspace := platformWorkspace(client)

	client.Get("/").AssertProp("newsletter", true)
	client.AssertDatabaseCount("contact_lists", 0)
	client.From("/").Post("/newsletter-subscriptions", url.Values{"email": {"ana@example.com"}}).AssertRedirect("/")
	client.From("/").Post("/newsletter-subscriptions", url.Values{"email": {"bo@example.com"}}).AssertRedirect("/")

	client.AssertDatabaseCount("contact_lists", 1)
	client.AssertDatabaseHas("contact_lists", map[string]any{
		"workspace_id": workspace.ID, "name": "Sesame Mail Newsletter", "double_opt_in": true, "from_address": "contact@sesamemail.app",
	})
}

func TestTheNewsletterListCanBeRenamed(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SAAS_ENABLED":           "true",
		"SESAME_NEWSLETTER_LIST": "Product news", "SESAME_NEWSLETTER_FROM": "news@example.com",
	}))
	queuetest.New(client)
	platformWorkspace(client)

	client.From("/").Post("/newsletter-subscriptions", url.Values{"email": {"ana@example.com"}}).AssertRedirect("/")

	client.AssertDatabaseHas("contact_lists", map[string]any{"name": "Product news", "from_address": "news@example.com"})
	client.AssertDatabaseMissing("contact_lists", map[string]any{"name": "Sesame Mail Newsletter"})
}

func TestProductNewsIsOptionalAtSignUp(t *testing.T) {
	client := saasClient(t)
	email := "ada-" + str.UUID7() + "@example.com"
	form := signUpForm()
	form.Set("email", email)

	client.Post("/register", form).AssertRedirect("/verify-email")

	if must(model.Query[models.User]().WhereEq("email", email).First(client.Context())).MarketingConsentAt != nil {
		t.Error("ada has consent she didn't give")
	}
}

func TestConfirmingTheEmailJoinsTheNewsletter(t *testing.T) {
	client, list := newsletterClient(t, true)
	emails := mailtest.New(client)
	email := "ada-" + str.UUID7() + "@example.com"
	form := signUpForm()
	form.Set("email", email)
	form.Set("marketing_consent", "1")
	client.Post("/register", form).AssertRedirect("/verify-email")

	user := must(model.Query[models.User]().WhereEq("email", email).First(client.Context()))
	if user.MarketingConsentAt == nil {
		t.Error("the consent isn't recorded")
	}
	if status := newsStatus(client, &list, email); status != "" {
		t.Errorf("joined before confirming: %q", status)
	}
	workspace := must(models.WorkspacesOf(&user).First(client.Context()))
	link := must(url.Parse(emails.Queued[mails.VerifyEmail]()[0].Mailable.URL))
	client.ActingAs(&user).Get(link.RequestURI()).AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")

	if status := newsStatus(client, &list, email); status != models.MemberSubscribed {
		t.Errorf("status = %q", status)
	}
}

func TestConfirmingAnEmailWithoutConsentKeepsExistingNewsletterSubscription(t *testing.T) {
	client, list := newsletterClient(t, false)
	emails := mailtest.New(client)
	email := "subscriber-" + str.UUID7() + "@example.com"

	client.From("/").Post("/newsletter-subscriptions", url.Values{"email": {email}}).AssertRedirect("/")
	if status := newsStatus(client, &list, email); status != models.MemberSubscribed {
		t.Fatalf("status before signup = %q, want subscribed", status)
	}

	form := signUpForm()
	form.Set("email", email)
	client.Post("/register", form).AssertRedirect("/verify-email")

	user := must(model.Query[models.User]().WhereEq("email", email).First(client.Context()))
	workspace := must(models.WorkspacesOf(&user).First(client.Context()))
	link := must(url.Parse(emails.Queued[mails.VerifyEmail]()[0].Mailable.URL))
	client.ActingAs(&user).Get(link.RequestURI()).AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")

	if status := newsStatus(client, &list, email); status != models.MemberSubscribed {
		t.Errorf("status after verifying without marketing consent = %q, want subscribed", status)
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

func TestANewsletterListWithoutASenderGetsTheDefault(t *testing.T) {
	client := saasClient(t)
	queuetest.New(client)
	workspace := platformWorkspace(client)
	check(model.Create(client.Context(), &models.ContactList{WorkspaceID: workspace.ID, Name: "Sesame Mail Newsletter", DoubleOptIn: true}))

	client.From("/").Post("/newsletter-subscriptions", url.Values{"email": {"ana@example.com"}}).AssertRedirect("/")

	client.AssertDatabaseHas("contact_lists", map[string]any{"name": "Sesame Mail Newsletter", "from_address": "contact@sesamemail.app"})
}

func TestPublicAndMarketingPagesHaveFullSEOMetadata(t *testing.T) {
	client := saasClient(t)

	pages := []struct {
		path    string
		title   string
		schemas []string
	}{
		{"/", "Sesame Mail: all your email, on your own AWS", []string{"WebSite", "Organization", "SoftwareApplication"}},
		{"/send", "Send: transactional email on your own Amazon SES · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/inbox", "Inbox: a shared inbox for your team · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/marketing", "Marketing: lists, signup forms and campaigns · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/pricing", "Pricing · Sesame Mail", []string{"WebPage", "BreadcrumbList", "SoftwareApplication", "FAQPage"}},
		{"/aws", "Bring your own AWS · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/developers", "Developers: REST API and MCP server · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/docs/api", "API reference · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/self-hosting", "Self-host Sesame with Docker Compose · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/terms", "Terms of service · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
		{"/privacy", "Privacy policy · Sesame Mail", []string{"WebPage", "BreadcrumbList"}},
	}

	for _, page := range pages {
		res := client.Get(page.path).AssertOK().
			AssertTitle(page.title).
			AssertMeta("og:title", page.title).
			AssertMeta("og:type", "website").
			AssertMeta("og:site_name", "Sesame Mail").
			AssertMeta("og:locale", "en_US").
			AssertMeta("og:url", "http://example.com"+page.path).
			AssertMeta("og:image", "http://example.com/og-image.png").
			AssertMeta("og:image:width", "1200").
			AssertMeta("og:image:height", "630").
			AssertMeta("twitter:card", "summary_large_image").
			AssertMeta("twitter:image", "http://example.com/og-image.png").
			AssertLink("canonical", "http://example.com"+page.path).
			AssertMetaMissing("robots")
		for _, schema := range page.schemas {
			res.AssertSchema(schema)
		}
	}
}

func TestRobotsAndSitemapInSaasMode(t *testing.T) {
	saas := saasClient(t)

	saas.Get("/robots.txt").AssertOK().
		AssertHeaderContains("Content-Type", "text/plain").
		AssertSee("Allow: /").
		AssertSee("Disallow: /w/").
		AssertSee("Disallow: /admin/").
		AssertSee("Sitemap: http://example.com/sitemap.xml")

	sitemap := saas.Get("/sitemap.xml").AssertOK().
		AssertHeaderContains("Content-Type", "application/xml")

	var parsed struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	check(xml.Unmarshal([]byte(sitemap.Body), &parsed))
	if len(parsed.URLs) != 11 {
		t.Fatalf("sitemap URL count = %d, want 11", len(parsed.URLs))
	}
	for _, want := range []string{
		"http://example.com/",
		"http://example.com/send",
		"http://example.com/pricing",
		"http://example.com/docs/api",
		"http://example.com/self-hosting",
		"http://example.com/privacy",
	} {
		if !strings.Contains(sitemap.Body, "<loc>"+want+"</loc>") {
			t.Errorf("sitemap missing %s", want)
		}
	}
}

func TestRobotsAndSitemapInSelfHostedMode(t *testing.T) {
	selfHosted := tests.New(t)
	selfHosted.Get("/robots.txt").AssertOK().
		AssertSee("Disallow: /").
		AssertDontSee("Sitemap:")
	selfHosted.Get("/sitemap.xml").AssertNotFound()
}

func TestNonIndexableAndErrorRoutesHaveNoindex(t *testing.T) {
	client := saasClient(t)
	user, workspace := tests.Member(client, models.Owner)

	client.Get("/login").AssertOK().AssertMeta("robots", "noindex, follow")
	client.Get("/register").AssertOK().
		AssertMeta("robots", "noindex, follow").
		AssertMeta("og:image", "http://example.com/og-image.png")
	client.Get("/forgot-password").AssertOK().AssertMeta("robots", "noindex, nofollow")

	client.Get("/does-not-exist").AssertNotFound().
		AssertMeta("robots", "noindex, follow").
		AssertLinkMissing("canonical")

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/overview").AssertOK().
		AssertMeta("robots", "noindex, nofollow")
}
