package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/internal/audience"
	"app/models"
	"app/tests"
)

func previewTemplate(client *laraveltest.Client, workspace *models.Workspace) models.Template {
	template, _ := newTemplate(client, workspace, models.TemplateMarketing, `<p>{{ city }}</p><a href="{{ unsubscribe_url }}">Leave</a>`)

	return template
}

func subscribe(client *laraveltest.Client, list *models.ContactList, email, name, city string) {
	attributes := map[string]any{}
	if city != "" {
		attributes["city"] = city
	}
	must2(audience.Subscribe(client.Context(), list, audience.NewMember{Email: email, Name: name, Attributes: attributes}, audience.Consent{Kind: models.ConsentAPI, Attested: true}))
}

func TestMissingFieldsRenderEmptyAndCountTheContactsLackingThem(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	template := previewTemplate(client, &workspace)
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(client.Context(), &list))
	subscribe(client, &list, "bo@example.com", "", "Porto")
	subscribe(client, &list, "cy@example.com", "", "")
	client.Travel(time.Minute)
	subscribe(client, &list, "ana@example.com", "Ana Lima", "Lisbon")
	as := client.ActingAs(&user)

	as.Get(templatePath(&workspace, &template)).
		AssertProp("sample", "typical").
		AssertProp("preview.subject", "Hi Ana").
		AssertProp("missing", []any{})

	as.Get(templatePath(&workspace, &template)+"?sample=missing").
		AssertProp("sample", "missing").
		AssertProp("preview.subject", "Hi").
		AssertProp("missing", []any{
			map[string]any{"variable": "first_name", "contacts": 2},
			map[string]any{"variable": "city", "contacts": 1},
		})
}

func TestMembersSendTheDraftToThemselves(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	user, workspace := tests.Member(client, models.CampaignManager)
	template := previewTemplate(client, &workspace)
	as := client.ActingAs(&user)

	as.Post(templatePath(&workspace, &template)+"/test-sends", nil).AssertFlash("toast", "The test wasn't sent: verify a sender first.")
	client.AssertDatabaseCount("messages", 0)

	tests.VerifiedDomain(client, &workspace, "acme.io")
	as.Post(templatePath(&workspace, &template)+"/test-sends", nil).AssertFlash("toast", "Test sent to "+user.Email+".")
	message := must(model.Query[models.Message]().First(client.Context()))
	if message.Source != models.FromTest || message.RecipientsPreview != user.Email {
		t.Errorf("message = %s %s", message.Source, message.RecipientsPreview)
	}
}

func TestShareLinksShowSampleDataForAWeek(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	template := previewTemplate(client, &workspace)

	link := client.ActingAs(&user).Post(templatePath(&workspace, &template)+"/preview-shares", nil).Flash[string]("share_url")
	if !strings.Contains(link, "/preview/s/") {
		t.Fatalf("share_url = %q", link)
	}

	guest := client.NewBrowser()
	guest.Get(link).
		AssertOK().
		AssertSee("Hi Ana").
		AssertHeaderContains("Content-Security-Policy", "default-src 'none'")
	guest.Get(strings.Replace(link, "signature=", "signature=0", 1)).AssertForbidden()

	client.Travel(8 * 24 * time.Hour)
	guest.Get(link).AssertForbidden()
}
