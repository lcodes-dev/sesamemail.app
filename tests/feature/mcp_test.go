package feature_test

import (
	"encoding/json"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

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
	if want := []string{"get_template", "list_assets", "list_templates", "list_variables", "list_workspaces"}; !slices.Equal(names, want) {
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
