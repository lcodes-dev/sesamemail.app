package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func TestThePanelShowsHowToConnectUntilAnAppIs(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)

	client.ActingAs(&user).Get(templatesPath(&workspace)).
		AssertProp("ai.connected", nil).
		AssertProp("ai.reachable", false).
		AssertProp("ai.activity", []any{})
}

func TestOnceConnectedThePanelNamesTheAppAndItsRecentCalls(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Developer)
	_, elsewhere := tests.Member(client, models.Developer)
	app := models.OauthClient{ClientID: "ssm_client_claude", Name: "Claude", RedirectURIs: db.JSON[[]string]{V: []string{"https://claude.ai/api/mcp/auth_callback"}}}
	check(model.Create(ctx, &app))
	must2(models.ConnectApp(ctx, user.ID, &app, workspace.ID))
	token := must(model.Query[models.PersonalAccessToken]().First(ctx))
	check(models.RecordMcpCall(ctx, &token, &workspace, "update_template", "welcome → v2"))
	check(models.RecordMcpCall(ctx, &token, &elsewhere, "list_templates", "3 templates"))

	response := client.ActingAs(&user).Get("/w/"+workspace.Slug+"/developers").
		AssertProp("ai.connected", "Claude").
		AssertProp("ai.activity.0.tool", "update_template").
		AssertProp("ai.activity.0.summary", "welcome → v2").
		AssertProp("connections.0.name", "Claude").
		AssertProp("connections.0.connected_by", user.Name).
		AssertProp("connections.0.mine", true).
		AssertProp("connections.0.can_write", true)
	if activity := response.Prop[[]any]("ai.activity"); len(activity) != 1 {
		t.Errorf("activity = %v", activity)
	}
}

func TestTeammatesSeeWhoConnectedAnApp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Developer)
	teammate := tests.MemberOf(client, &workspace, models.CampaignManager)
	app := models.OauthClient{ClientID: "ssm_client_codex", Name: "Codex", RedirectURIs: db.JSON[[]string]{V: []string{"http://127.0.0.1/callback"}}}
	check(model.Create(ctx, &app))
	must2(models.ConnectApp(ctx, user.ID, &app, workspace.ID))

	client.ActingAs(&teammate).Get("/w/"+workspace.Slug+"/developers").
		AssertProp("ai.connected", nil).
		AssertProp("connections.0.connected_by", user.Name).
		AssertProp("connections.0.mine", false)
}
