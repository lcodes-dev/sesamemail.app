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

	response := client.ActingAs(&user).Get("/w/"+workspace.Slug+"/ai-connections").
		AssertProp("ai.connected", "Claude").
		AssertProp("ai.activity.0.tool", "update_template").
		AssertProp("ai.activity.0.summary", "welcome → v2")
	if activity := response.Prop[[]any]("ai.activity"); len(activity) != 1 {
		t.Errorf("activity = %v", activity)
	}
}
