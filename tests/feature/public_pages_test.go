package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"uuid"

	"app/audience"
	"app/models"
	"app/tests"
)

func signupForm(client *laraveltest.Client, workspace *models.Workspace, list *models.ContactList) models.SignupForm {
	form := models.SignupForm{
		WorkspaceID: workspace.ID, ListID: list.ID, Enabled: true,
		Settings: db.NewJSON(models.SignupSettings{
			Title: "Join us", Fields: []models.SignupField{{Key: "company", Label: "Company"}}, Consent: "I agree", Success: "Welcome",
		}),
		AllowedOrigins: db.NewJSON([]string{"https://acme.example"}),
	}
	check(model.Create(client.Context(), &form))

	return form
}

func TestAListGetsASignUpForm(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, false)
	path := "/w/" + workspace.Slug + "/contact-lists/" + list.ID.String()

	client.ActingAs(&user).PutJSON(path+"/signup-form", map[string]any{
		"enabled": true, "title": "Join us", "fields": []map[string]string{{"label": "Company size"}}, "allowed_origins": []string{"https://Acme.example/blog"},
	})

	form := must(model.Query[models.SignupForm]().WhereEq("list_id", list.ID).First(client.Context()))
	if fields := form.Settings.V.Fields; len(fields) != 1 || fields[0].Key != "company_size" {
		t.Errorf("fields = %+v", fields)
	}
	if origins := form.AllowedOrigins.V; len(origins) != 1 || origins[0] != "https://acme.example" {
		t.Errorf("origins = %v", origins)
	}
	client.ActingAs(&user).PutJSON(path+"/signup-form", map[string]any{"title": "x", "allowed_origins": []string{"acme"}}).AssertInvalid("allowed_origins.0")
}

func TestSomebodyJoinsFromTheFormsPage(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	form := signupForm(client, &workspace, &list)
	page := "/f/" + form.ID.String()

	client.Get(page).AssertOK().AssertProp("form.settings.title", "Join us")
	client.From(page).Post(page+"/signups", url.Values{"email": {"Ana@gmail.com"}, "fields[company]": {"Acme"}, "fields[other]": {"x"}}).AssertRedirectContains(page)

	contact := must(model.Query[models.Contact]().WhereEq("email", "ana@gmail.com").First(client.Context()))
	if attributes := contact.Attributes.V; attributes["company"] != "Acme" || len(attributes) != 1 {
		t.Errorf("attributes = %v", attributes)
	}
	client.AssertDatabaseHas("list_members", db.Values{"contact_id": contact.ID, "status": models.MemberPending})
	client.AssertDatabaseHas("consent_records", db.Values{"contact_id": contact.ID, "kind": models.ConsentForm})
}

func TestAFormChangesNothingAboutSomebodyKnown(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	page := "/f/" + signupForm(client, &workspace, &list).ID.String()
	contact, _, err := audience.Upsert(client.Context(), workspace.ID, audience.NewMember{Email: "ana@gmail.com", Attributes: map[string]any{"company": "Acme"}})
	check(err)

	client.Post(page+"/signups", url.Values{"email": {"ana@gmail.com"}, "fields[company]": {"Evil"}})

	client.Refresh(&contact)
	if contact.Attributes.V["company"] != "Acme" {
		t.Errorf("attributes = %v", contact.Attributes.V)
	}
}

func TestAMistypedAddressIsTurnedAway(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	form := signupForm(client, &workspace, &list)

	client.Post("/f/"+form.ID.String()+"/signups", url.Values{"email": {"ana@gmial.com"}, "fields[company]": {""}}).AssertInvalid("email")
	client.AssertDatabaseCount("contacts", 0)
}

func TestABotThatFillsTheHiddenFieldJoinsNothing(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	page := "/f/" + signupForm(client, &workspace, &list).ID.String()

	client.Post(page+"/signups", url.Values{"email": {"ana@gmail.com"}, "website": {"spam"}})
	client.Post(page, url.Values{"email": {"ana@gmail.com"}, "website": {"spam"}})

	client.AssertDatabaseCount("contacts", 0)
}

func TestAnHTMLFormOnTheCustomersSite(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	page := "/f/" + signupForm(client, &workspace, &list).ID.String()

	client.Post(page, url.Values{"email": {"ana@gmail.com"}}).AssertRedirect(page + "?done=1")
	client.AssertDatabaseCount("contacts", 1)

	next := client.Post(page, url.Values{"email": {"bo@gmial.com"}, "name": {"Bo"}}).AssertRedirectContains(page + "?with=").Header.Get("Location")
	client.Get(next).AssertProp("answers.email", "bo@gmial.com").AssertProp("answers.name", "Bo")
	client.AssertDatabaseCount("contacts", 1)
}

func TestAnHTMLFormGoesThroughTheBotCheck(t *testing.T) {
	client := turnstileClient(t).WithoutRedirects()
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	page := "/f/" + signupForm(client, &workspace, &list).ID.String()

	client.Post(page, url.Values{"email": {"ana@gmail.com"}}).AssertRedirectContains(page + "?with=")
	client.AssertDatabaseCount("contacts", 0)
}

func TestAScriptSignsUpFromAnAllowedSite(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, false)
	page := "/f/" + signupForm(client, &workspace, &list).ID.String()
	answers := map[string]any{"email": "ana@gmail.com", "fields": map[string]string{"company": "Acme"}}

	client.WithHeader("Origin", "https://evil.example").PostJSON(page, answers).AssertForbidden()
	acme := client.WithHeader("Origin", "https://acme.example")
	acme.PostJSON(page, answers).AssertOK().AssertHeader("Access-Control-Allow-Origin", "https://acme.example").AssertJSONPath("status", "subscribed")
	acme.PostJSON(page, map[string]any{"email": "bo@gmial.com"}).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("message", "Did you mean bo@gmail.com?")
}

func TestAClosedFormIsGone(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	form := signupForm(client, &workspace, &list)
	check(model.Update(client.Context(), &form, db.Values{"enabled": false}))

	client.Get("/f/" + form.ID.String()).AssertNotFound()
	client.Get("/f/" + uuid.New().String()).AssertNotFound()
}

func TestPublishedCampaignsCanBeReadOnline(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "ana@example.com")
	owner := client.ActingAs(&s.owner)
	lists := "/w/" + s.workspace.Slug + "/contact-lists/" + s.list.ID.String()

	owner.PutJSON(lists+"/archive", map[string]any{"enabled": true})
	list := must(model.Find[models.ContactList](client.Context(), s.list.ID))
	archive := "/a/" + *list.ArchiveSlug
	client.Get(archive).AssertOK().AssertHeader("X-Robots-Tag", "noindex").AssertPropCount("issues", 0)
	client.Get(archive + "/" + campaign.ID.String()).AssertNotFound()

	owner.Post(campaignPath(&s.workspace, &campaign)+"/publication", nil)
	client.Get(archive).AssertProp("issues.0.subject", "Spring is here")
	page := client.Get(archive + "/" + campaign.ID.String()).AssertOK().Body
	if !strings.Contains(page, "<p>Hi </p>") || strings.Contains(page, "Leave") || strings.Contains(page, "sesame.invalid") {
		t.Errorf("page = %s", page)
	}
	client.Get(archive+"/"+campaign.ID.String()+"?inline=1").AssertOK().AssertDontSee("all issues").
		AssertHeaderContains("Content-Security-Policy", "frame-ancestors 'self'; sandbox allow-popups")
	client.Get(archive + "/feed").AssertOK().AssertSee("<title>Spring is here</title>")

	owner.PutJSON(lists+"/archive", map[string]any{"enabled": false})
	client.Get(archive).AssertNotFound()
	client.Get(archive + "/" + campaign.ID.String()).AssertNotFound()
}
