package feature_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/tests"
)

func issueToken(client *laraveltest.Client, role models.Role, abilities []models.Ability, restricted bool) (models.Workspace, string) {
	user, workspace := tests.Member(client, role)
	var restriction *models.Workspace
	if restricted {
		restriction = &workspace
	}
	_, plaintext := must2(models.IssueAccessToken(client.Context(), &user, "Claude", restriction, abilities))

	return workspace, plaintext
}

func rpc(client *laraveltest.Client, token, method string, params map[string]any) map[string]any {
	return client.WithToken(token).
		WithHeader("Accept", "application/json, text/event-stream").
		PostBody("/mcp", "application/json", must(json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}))).
		AssertOK().
		JSON[map[string]any]()["result"].(map[string]any)
}

func callTool(client *laraveltest.Client, token, tool string, arguments map[string]any) map[string]any {
	return rpc(client, token, "tools/call", map[string]any{"name": tool, "arguments": arguments})
}

func structured(result map[string]any) map[string]any {
	return result["structuredContent"].(map[string]any)
}

var readOnly = []models.Ability{models.TemplatesRead}

func TestMCPRequestsWithoutAValidTokenAreUnauthenticated(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/mcp", map[string]any{}).AssertUnauthorized()
	client.WithToken("ssm_pat_nope_nope").PostJSON("/mcp", map[string]any{}).AssertUnauthorized()
}

func TestTheServerListsItsTools(t *testing.T) {
	client := tests.New(t)
	_, token := issueToken(client, models.Developer, readOnly, true)

	var names []string
	for _, tool := range rpc(client, token, "tools/list", map[string]any{})["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	slices.Sort(names)
	// Nothing an AI harness can call approves a version or sends mail.
	want := []string{
		"create_template", "get_preview_url", "get_template", "lint_template", "list_assets", "list_templates",
		"list_variables", "list_workspaces", "render_preview", "update_template", "upload_asset",
	}
	if !slices.Equal(names, want) {
		t.Errorf("tools = %v, want %v", names, want)
	}
}

func TestTheReadToolsSeeTheTokensWorkspace(t *testing.T) {
	client := tests.New(t)
	workspace, token := issueToken(client, models.Developer, readOnly, true)
	newTemplate(client, &workspace, models.TemplateMarketing, "<p>Hello</p>")

	workspaces := structured(callTool(client, token, "list_workspaces", map[string]any{}))["workspaces"].([]any)
	if slug := workspaces[0].(map[string]any)["slug"]; slug != workspace.Slug {
		t.Errorf("workspace = %v", slug)
	}
	listed := structured(callTool(client, token, "list_templates", map[string]any{}))["templates"].([]any)[0].(map[string]any)
	if listed["slug"] != "welcome" || listed["draft_version"] != float64(1) {
		t.Errorf("template = %v", listed)
	}
	template := structured(callTool(client, token, "get_template", map[string]any{"template": "welcome"}))
	if template["draft"].(map[string]any)["subject"] != "Hi {{ first_name }}" || template["approved"] != nil {
		t.Errorf("template = %v", template)
	}
	if builtIn := structured(callTool(client, token, "list_variables", map[string]any{}))["built_in"].([]any); builtIn[0] != "email" {
		t.Errorf("built in = %v", builtIn)
	}
	if assets := structured(callTool(client, token, "list_assets", map[string]any{}))["assets"].([]any); len(assets) != 0 {
		t.Errorf("assets = %v", assets)
	}

	if n := must(model.Related[models.McpCall](&workspace, "mcp_calls").Count(client.Context())); n != 4 {
		t.Errorf("workspace calls = %d", n)
	}
	client.AssertDatabaseCount("mcp_calls", 5)
}

func TestTokensNeverReachOtherWorkspaces(t *testing.T) {
	client := tests.New(t)
	_, token := issueToken(client, models.Owner, readOnly, true)
	_, other := tests.Member(client, models.Owner)
	newTemplate(client, &other, models.TemplateMarketing, "<p>Hello</p>")
	_, unrestricted := issueToken(client, models.Owner, readOnly, false)

	for _, call := range []struct {
		token string
		args  map[string]any
	}{
		{token, map[string]any{"workspace": other.Slug}},
		{unrestricted, map[string]any{"workspace": other.Slug}},
		{unrestricted, map[string]any{}},
	} {
		if result := callTool(client, call.token, "list_templates", call.args); result["isError"] != true {
			t.Errorf("list_templates(%v) = %v", call.args, result)
		}
	}
}

var edit = []models.Ability{models.TemplatesRead, models.TemplatesWrite}

func TestEverySaveOverMCPIsANewVersion(t *testing.T) {
	client := tests.New(t)
	workspace, token := issueToken(client, models.CampaignManager, edit, true)

	created := structured(callTool(client, token, "create_template", map[string]any{"name": "Spring sale", "kind": "marketing", "subject": "Hi", "html": "<p>Sale</p>"}))
	if created["version"] != float64(1) || created["lint"].([]any)[0].(map[string]any)["level"] != "error" {
		t.Errorf("created = %v", created)
	}

	updated := structured(callTool(client, token, "update_template", map[string]any{
		"template": "spring-sale",
		"subject":  "Hi {{ first_name }}",
		"html":     `<p>Sale</p><a href="{{ unsubscribe_url }}">Unsubscribe</a>`,
		"note":     "Add the unsubscribe link",
	}))
	if updated["version"] != float64(2) || len(updated["lint"].([]any)) != 0 || !strings.Contains(updated["preview_url"].(string), "/templates/") {
		t.Errorf("updated = %v", updated)
	}

	template := must(model.Related[models.Template](&workspace, "templates").First(client.Context()))
	draft := must(actions.CurrentDraft(client.Context(), &template))
	if draft.Number != 2 || draft.Source != models.SourceMCP || draft.CreatedByToken == nil || *draft.Note != "Add the unsubscribe link" {
		t.Errorf("draft = %+v", draft)
	}
	if template.ApprovedVersionID != nil {
		t.Error("an MCP save approved the template")
	}

	if preview := structured(callTool(client, token, "render_preview", map[string]any{"template": "spring-sale"})); preview["subject"] != "Hi Ana" {
		t.Errorf("preview = %v", preview)
	}
	lint := structured(callTool(client, token, "lint_template", map[string]any{"template": "spring-sale", "subject": "Hi", "html": "<p>No link</p>"}))
	if lint["issues"].([]any)[0].(map[string]any)["level"] != "error" {
		t.Errorf("lint = %v", lint)
	}
}

func TestImagesUploadOnceAndOnlyAsImages(t *testing.T) {
	client := tests.New(t)
	workspace, token := issueToken(client, models.Developer, edit, true)
	// A 1×1 transparent PNG.
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="

	for range 2 {
		uploaded := structured(callTool(client, token, "upload_asset", map[string]any{"filename": "dot.png", "data": png}))
		if !strings.HasSuffix(uploaded["url"].(string), ".png") {
			t.Errorf("uploaded = %v", uploaded)
		}
	}
	if n := must(model.Related[models.TemplateAsset](&workspace, "template_assets").Count(client.Context())); n != 1 {
		t.Errorf("assets = %d", n)
	}

	if refused := callTool(client, token, "upload_asset", map[string]any{"filename": "x.png", "data": "aGVsbG8="}); refused["isError"] != true {
		t.Errorf("text upload = %v", refused)
	}
}

func TestReadTokensAndSupportStaffCannotChangeTemplates(t *testing.T) {
	client := tests.New(t)
	create := map[string]any{"name": "Nope", "kind": "marketing", "subject": "Hi", "html": "<p>Hi</p>"}

	_, readToken := issueToken(client, models.Developer, readOnly, true)
	_, viewer := issueToken(client, models.Viewer, edit, true)
	for _, token := range []string{readToken, viewer} {
		if result := callTool(client, token, "create_template", create); result["isError"] != true {
			t.Errorf("create_template = %v", result)
		}
	}
	client.AssertDatabaseCount("templates", 0)
}
