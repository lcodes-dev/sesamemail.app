package feature_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/models"
	"app/tests"
)

type renderCase struct {
	Case     string         `json:"case"`
	Subject  string         `json:"subject"`
	HTML     string         `json:"html"`
	Text     *string        `json:"text"`
	Vars     map[string]any `json:"vars"`
	Error    bool           `json:"error"`
	Expected *struct {
		Subject string  `json:"subject"`
		HTML    string  `json:"html"`
		Text    *string `json:"text"`
	} `json:"expected"`
}

func TestTemplatesRenderTheSharedFixtures(t *testing.T) {
	var cases []renderCase
	check(json.Unmarshal(must(os.ReadFile("testdata/templates.json")), &cases))

	for _, c := range cases {
		rendered, err := actions.RenderParts(c.Subject, c.HTML, c.Text, c.Vars)
		switch {
		case c.Error && err != nil:
		case c.Error || err != nil:
			t.Errorf("%s: %+v %v", c.Case, rendered, err)
		case rendered.Subject != c.Expected.Subject || rendered.HTML != c.Expected.HTML || !equalPtr(rendered.Text, c.Expected.Text):
			t.Errorf("%s:\n got  %q %q %v\n want %q %q %v", c.Case, rendered.Subject, rendered.HTML, deref(rendered.Text), c.Expected.Subject, c.Expected.HTML, deref(c.Expected.Text))
		}
	}
}

func equalPtr(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}

	return *s
}

func newTemplate(client *laraveltest.Client, workspace *models.Workspace, kind models.TemplateKind, html string) (models.Template, models.TemplateVersion) {
	template := models.Template{WorkspaceID: workspace.ID, Name: "Welcome", Slug: "welcome", Kind: kind}
	check(model.Create(client.Context(), &template))
	version := must(actions.SaveVersion(client.Context(), &template, actions.Draft{Subject: "Hi {{ first_name }}", HTML: html}, actions.Author{}))

	return template, version
}

func templatesPath(workspace *models.Workspace) string {
	return "/w/" + workspace.Slug + "/templates"
}

func templatePath(workspace *models.Workspace, template *models.Template) string {
	return templatesPath(workspace) + "/" + template.ID.String()
}

func TestEverySaveIsANewVersionAndUnchangedSavesAreNot(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	as := client.ActingAs(&user)

	as.PostJSON(templatesPath(&workspace), map[string]any{"name": "Spring sale", "kind": "marketing"}).
		AssertRedirectContains(templatesPath(&workspace) + "/")
	template := must(model.Related[models.Template](&workspace, "templates").First(client.Context()))
	if template.Slug != "spring-sale" {
		t.Errorf("slug = %s", template.Slug)
	}
	first := must(actions.CurrentDraft(client.Context(), &template))
	if first.Number != 1 || first.CreatedByUser == nil || *first.CreatedByUser != user.ID || len(first.Lint.V) != 0 {
		t.Errorf("first = %d %v %v", first.Number, first.CreatedByUser, first.Lint.V)
	}

	save := map[string]any{"subject": "Sale!", "html": `<p>{{ first_name }}</p><a href="{{ unsubscribe_url }}">Leave</a>`, "note": "shorter"}
	for range 2 {
		as.PutJSON(templatePath(&workspace, &template), save).AssertRedirectContains(templatePath(&workspace, &template))
	}

	client.AssertDatabaseCount("template_versions", 2)
	as.Get(templatesPath(&workspace)).
		AssertInertia("templates/Index").
		AssertProp("templates.0.draft_number", 2).
		AssertProp("templates.0.approved_number", nil)
	template = must(model.Find[models.Template](client.Context(), template.ID))
	draft := must(actions.CurrentDraft(client.Context(), &template))
	if draft.Number != 2 || draft.Note == nil || *draft.Note != "shorter" {
		t.Errorf("draft = %d %v", draft.Number, draft.Note)
	}
	if must(model.Find[models.TemplateVersion](client.Context(), first.ID)).Subject != first.Subject {
		t.Error("the first version changed")
	}

	as.PostJSON(templatesPath(&workspace), map[string]any{"name": "Spring sale", "kind": "transactional"}).
		AssertRedirectContains(templatesPath(&workspace) + "/")
	if !must(model.Related[models.Template](&workspace, "templates").WhereEq("slug", "spring-sale-2").Exists(client.Context())) {
		t.Error("the second template isn't spring-sale-2")
	}
}

func TestLintBlocksApprovalUntilTheErrorsAreFixed(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	template, broken := newTemplate(client, &workspace, models.TemplateMarketing, "<style>p {}</style><p>{{ nickname }}</p>")

	want := []models.LintIssue{
		{Level: models.LintError, Message: "Add a {{ unsubscribe_url }} link so people can leave the list."},
		{Level: models.LintWarning, Message: "No contact has nickname, so {{ nickname }} renders empty."},
		{Level: models.LintWarning, Message: "Some email clients drop <style> blocks; put the styles that matter inline."},
	}
	if !slices.Equal(broken.Lint.V, want) {
		t.Errorf("lint = %v", broken.Lint.V)
	}

	as := client.ActingAs(&user)
	as.PostJSON(templatePath(&workspace, &template)+"/approvals", map[string]any{"version_id": broken.ID}).AssertInvalid("version_id")

	template = must(model.Find[models.Template](client.Context(), template.ID))
	fixed := must(actions.SaveVersion(client.Context(), &template, actions.Draft{
		Subject: "Hi",
		HTML:    `<p>{{ first_name }}</p><a href="{{ unsubscribe_url }}">Leave</a>`,
	}, actions.Author{}))
	if fixed.HasErrors() {
		t.Errorf("fixed lint = %v", fixed.Lint.V)
	}

	as.PostJSON(templatePath(&workspace, &template)+"/approvals", map[string]any{"version_id": fixed.ID}).
		AssertRedirectContains(templatePath(&workspace, &template))
	if approved := must(model.Find[models.Template](client.Context(), template.ID)).ApprovedVersionID; approved == nil || *approved != fixed.ID {
		t.Errorf("approved = %v", approved)
	}
}

func TestCampaignManagersEditAndApproveTemplates(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	template, version := newTemplate(client, &workspace, models.TemplateTransactional, "<p>{{ code }}</p>")
	if len(version.Lint.V) != 0 {
		t.Errorf("lint = %v", version.Lint.V)
	}
	as := client.ActingAs(&user)

	page := as.Get(templatePath(&workspace, &template)).
		AssertInertia("templates/Show").
		AssertProp("can_edit", true).
		AssertProp("preview.subject", "Hi Ana")
	if versions := page.Prop[[]any]("versions"); len(versions) != 1 {
		t.Errorf("versions = %d", len(versions))
	}
	as.PostJSON(templatePath(&workspace, &template)+"/approvals", map[string]any{"version_id": version.ID}).
		AssertRedirectContains(templatePath(&workspace, &template))
}

func TestTheSendAPIRendersTheApprovedVersionWithItsData(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	s := sendingWorkspace(client)
	user := must(model.Query[models.User]().First(client.Context()))
	template, version := newTemplate(client, &s.workspace, models.TemplateTransactional, "<p>Code {{ code }}</p>")
	send := map[string]any{"from": "hi@acme.io", "to": []string{"ana@example.com"}, "template": "welcome", "data": map[string]any{"first_name": "Ana", "code": "42"}}
	api := client.WithToken(s.key)

	api.PostJSON("/v1/send", send).AssertStatus(422).AssertJSONPath("error.message", "The template welcome has no approved version.")

	check(actions.Approve(client.Context(), &template, &version, &user))
	api.PostJSON("/v1/send", send).AssertAccepted()
	payload := must(model.Query[models.TransientPayload]().First(client.Context())).Content.Value
	if payload.Subject != "Hi Ana" || payload.HTML == nil || *payload.HTML != "<p>Code 42</p>" {
		t.Errorf("payload = %q %v", payload.Subject, payload.HTML)
	}

	api.PostJSON("/v1/send", map[string]any{"from": "hi@acme.io", "to": []string{"ana@example.com"}, "template": "welcome", "subject": "Hi"}).AssertStatus(422)
	api.PostJSON("/v1/send", map[string]any{"from": "hi@acme.io", "to": []string{"ana@example.com"}, "template": "nope"}).AssertStatus(422)
}

func TestImagesOnAddressesEmailClientsCannotReachAreFlagged(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	html := `<img src="http://cdn.acme.io/a.png"><img alt="x" src='https://localhost:8000/b.png'>
        <img src="https://cdn.acme.io/c.png"><img src="{{ logo }}"><IMG SRC=https://app.test/d.png>
        <img src="http://cdn.acme.io/a.png">`
	_, version := newTemplate(client, &workspace, models.TemplateTransactional, html)

	var messages []string
	for _, issue := range version.Lint.V {
		messages = append(messages, issue.Message)
	}
	want := []string{
		"Email clients can't load http://cdn.acme.io/a.png; images need a public https address.",
		"Email clients can't load https://localhost:8000/b.png; images need a public https address.",
		"Email clients can't load https://app.test/d.png; images need a public https address.",
	}
	if !slices.Equal(messages, want) {
		t.Errorf("lint = %q", messages)
	}
}

func TestImagesUploadOnceToThePublicDisk(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))
	user, workspace := tests.Member(client, models.Developer)
	template, _ := newTemplate(client, &workspace, models.TemplateTransactional, "<p>Hi</p>")
	as := client.ActingAs(&user).WithHeader("Referer", templatePath(&workspace, &template))
	image := webtest.FakeImage("image", "logo.png", 120, 40)

	for range 2 {
		as.Upload("/w/"+workspace.Slug+"/template-assets", nil, image).AssertRedirectContains(templatePath(&workspace, &template))
	}

	client.AssertDatabaseCount("template_assets", 1)
	asset := must(model.Related[models.TemplateAsset](&workspace, "template_assets").First(client.Context()))
	if asset.Filename != "logo.png" || asset.ContentType != "image/png" || !strings.HasPrefix(asset.Path, "template-assets/"+workspace.ID.String()+"/") {
		t.Errorf("asset = %s %s %s", asset.Filename, asset.ContentType, asset.Path)
	}
	client.Disk("public").AssertExists(asset.Path)

	page := as.Get(templatePath(&workspace, &template)).AssertInertia("templates/Show")
	if url := page.Prop[string]("assets.0.url"); !strings.HasSuffix(url, "/storage/"+asset.Path) {
		t.Errorf("url = %s", url)
	}

	as.Delete("/w/" + workspace.Slug + "/template-assets/" + asset.ID.String()).AssertRedirectContains(templatePath(&workspace, &template))
	client.Disk("public").AssertMissing(asset.Path)
}

func TestVersionsSavedAtOnceGetTheirOwnNumbers(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	template, _ := newTemplate(client, &workspace, models.TemplateTransactional, "<p>Hi</p>")

	var saving sync.WaitGroup
	for i := range 5 {
		saving.Go(func() {
			copy := template
			_, err := actions.SaveVersion(db.Concurrent(client.Context()), &copy, actions.Draft{Subject: "Hi", HTML: fmt.Sprintf("<p>Version %d</p>", i)}, actions.Author{})
			check(err)
		})
	}
	saving.Wait()

	numbers := must(model.Related[models.TemplateVersion](&template, "versions").OrderBy("number").Pluck[int](client.Context(), "number"))
	if !slices.Equal(numbers, []int{1, 2, 3, 4, 5, 6}) {
		t.Errorf("numbers = %v", numbers)
	}
}
