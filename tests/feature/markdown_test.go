package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/audience"
	"app/models"
	"app/tests"
)

func TestAMarkdownEmailIsSentAsHTMLInTheWorkspacesLayout(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	as := client.ActingAs(&user)
	as.PutJSON("/w/"+workspace.Slug+"/template-layout", map[string]any{"color": "#aa0000", "footer": "Acme, 1 Main St"})

	as.PostJSON(templatesPath(&workspace), map[string]any{"name": "Letter", "kind": "marketing", "format": "markdown"})
	template := must(model.Related[models.Template](&workspace, "templates").First(client.Context()))
	as.PutJSON(templatePath(&workspace, &template), map[string]any{"subject": "Hi", "markdown": "# News\n\n[Read]{.button}(https://acme.example)"})

	client.Refresh(&template)
	draft := must(actions.CurrentDraft(client.Context(), &template))
	for _, want := range []string{"News</h1>", "background:#aa0000", "Acme, 1 Main St", "{{ unsubscribe_url }}"} {
		if !strings.Contains(draft.HTML, want) {
			t.Errorf("no %q in %s", want, draft.HTML)
		}
	}
	if draft.Number != 2 || len(draft.Lint.V) != 0 {
		t.Errorf("draft %d has %v", draft.Number, draft.Lint.V)
	}
	as.PutJSON(templatePath(&workspace, &template), map[string]any{"subject": "Hi", "html": "<p>x</p>"}).AssertInvalid("markdown")
}

func TestALogoShowsInEmailsAlreadyWritten(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	as := client.ActingAs(&user)
	as.PostJSON("/w/"+workspace.Slug+"/emails", map[string]any{"kind": "marketing", "subject": "Hello", "markdown": "Hi"})
	template := must(model.Related[models.Template](&workspace, "templates").First(client.Context()))
	layout := map[string]any{"logo_url": "https://acme.example/logo.png", "logo_size": "large", "logo_align": "center", "color": "#aa0000"}

	preview := as.PostJSON(templatePath(&workspace, &template)+"/markdown-previews", map[string]any{"subject": "Hi", "markdown": "Hi", "layout": layout}).AssertOK()
	if !strings.Contains(preview.Body, "acme.example/logo.png") {
		t.Errorf("the preview has no logo: %s", preview.Body)
	}
	before := must(actions.CurrentDraft(client.Context(), &template))
	as.PutJSON("/w/"+workspace.Slug+"/template-layout", layout)

	after := must(actions.CurrentDraft(client.Context(), &template))
	if after.ID != before.ID || strings.Contains(before.HTML, "logo.png") || !strings.Contains(after.HTML, `logo.png" alt="" height="64"`) {
		t.Errorf("html = %s", after.HTML)
	}
}

func TestVariablesAreWhatTheListsPeopleHave(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(client.Context(), &list))
	for email, attributes := range map[string]map[string]any{"a@x.example": {"company name": "Acme", "city": ""}, "b@x.example": {}} {
		must2(audience.Subscribe(client.Context(), &list, audience.NewMember{Email: email, Attributes: attributes}, audience.Consent{Kind: models.ConsentAPI, Attested: true}))
	}
	must2(audience.Upsert(client.Context(), workspace.ID, audience.NewMember{Email: "c@x.example", Attributes: map[string]any{"plan": "pro"}}))

	as := client.ActingAs(&user)
	path := "/w/" + workspace.Slug + "/email-variables"
	as.GetJSON(path+"?list="+list.ID.String()).AssertOK().
		AssertJSONPath("people", 2).
		AssertJSONPath("variables.0.name", "first_name").AssertJSONPath("variables.0.missing", 2).
		AssertJSONPath("variables.3.name", "company_name").AssertJSONPath("variables.3.sample", "Acme").AssertJSONPath("variables.3.missing", 1).
		AssertJSONMissingPath("variables.4")
	as.GetJSON(path).AssertOK().AssertJSONPath("variables.4.name", "plan")

	vars := actions.ContactVars("a@x.example", nil, map[string]any{"company name": "Acme", "city": ""}, "", "")
	rendered := must(actions.RenderParts(`{{ company_name }} in {{ city | default("Rome") }}`, "", nil, vars))
	if rendered.Subject != "Acme in Rome" {
		t.Errorf("subject = %q", rendered.Subject)
	}
}

func TestMarkdownShowsWhileItsWritten(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	template := models.Template{WorkspaceID: workspace.ID, Name: "Letter", Slug: "letter", Kind: models.TemplateTransactional, Format: models.FormatMarkdown}
	check(model.Create(client.Context(), &template))
	path := templatePath(&workspace, &template) + "/markdown-previews"

	preview := client.ActingAs(&user).PostJSON(path, map[string]any{"subject": "Hi {{ first_name }}", "markdown": "**Yes**"}).AssertOK().AssertJSONPath("subject", "Hi Ana")
	if !strings.Contains(preview.Body, "Yes") || strings.Contains(preview.Body, "Unsubscribe") {
		t.Errorf("preview = %s", preview.Body)
	}
	client.ActingAs(&user).PostJSON(path, map[string]any{"subject": "Hi", "markdown": "{{ oops"}).AssertOK()
}

func TestAnEmailWrittenInPlaceIsReadyToUse(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	page := "/w/" + workspace.Slug + "/campaigns"
	as := client.ActingAs(&user).From(page)
	path := "/w/" + workspace.Slug + "/emails"

	as.PostJSON(path, map[string]any{"kind": "marketing", "subject": "Hello", "markdown": "[Read]{.button}(https://acme.example)"}).AssertRedirect(page)
	template := must(model.Related[models.Template](&workspace, "templates").First(client.Context()))
	if template.Name != "Hello" || template.ApprovedVersionID == nil {
		t.Fatalf("template = %+v, want it approved and named after its subject", template)
	}

	email := path + "/" + template.ApprovedVersionID.String()
	as.GetJSON(email).AssertOK().AssertJSONPath("html", `<p><a href="https://acme.example" title="sesame-button">Read</a></p>`+"\n")
	as.PutJSON(email, map[string]any{"kind": "marketing", "subject": "Hello again", "markdown": "Hi"}).AssertRedirect(page)
	first := *template.ApprovedVersionID
	client.Refresh(&template)
	if *template.ApprovedVersionID == first || *template.ApprovedVersionID != *template.DraftVersionID {
		t.Error("the change isn't what goes out")
	}

	as.PostJSON(path, map[string]any{"kind": "marketing", "subject": "Hello", "markdown": "{% if x %}Hi"}).AssertInvalid("markdown")
	if count := must(model.Related[models.Template](&workspace, "templates").Count(client.Context())); count != 1 {
		t.Errorf("%d templates, want the broken one left out", count)
	}

	stranger, _ := tests.Member(client, models.Member)
	client.ActingAs(&stranger).GetJSON(email).AssertStatus(404)
}

func TestAIToolsWriteMarkdown(t *testing.T) {
	client := tests.New(t)
	_, token := connectedApp(client, models.Member)

	created := structured(callTool(client, token, "create_template", map[string]any{"name": "Letter", "kind": "marketing", "subject": "Hi", "markdown": "Hello"}))
	if created["version"] != float64(1) {
		t.Fatalf("created = %v", created)
	}
	refused := callTool(client, token, "update_template", map[string]any{"template": "letter", "subject": "Hi", "html": "<p>x</p>"})
	if refused["isError"] != true {
		t.Errorf("refused = %v", refused)
	}
}
