package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/campaigns"
	"app/jobs"
	"app/models"
	"app/tests"
)

// Phase 6's checkpoint: an AI app signs in, writes a template, a person approves it, and a campaign sends it.
func TestAnAIDraftedTemplateReachesInboxesOnlyAfterAPersonApprovesIt(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client, queuetest.Except(jobs.SendMessage{}))
	ctx := client.Context()
	owner, workspace := tests.Member(client, models.Owner)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(ctx, &list))
	for _, email := range []string{"ana@example.com", "bo@example.com"} {
		subscribe(client, &list, email, "", "")
	}

	clientID := register(client)
	status, tokens := exchange(client, clientID, allow(t, client, &owner, clientID, &workspace), verifier)
	if status != 200 {
		t.Fatalf("token exchange = %d %v", status, tokens)
	}
	token := tokens["access_token"].(string)

	html := `<p>Hello {{ first_name | default("there") }}</p><a href="{{ unsubscribe_url }}">Unsubscribe</a>`
	callTool(client, token, "create_template", map[string]any{"name": "Winter news", "kind": "marketing", "subject": "Winter news", "html": html})
	updated := structured(callTool(client, token, "update_template", map[string]any{"template": "winter-news", "subject": "Winter is here", "html": html, "note": "Punchier subject"}))
	if updated["version"] != float64(2) {
		t.Fatalf("update_template = %v", updated)
	}

	template := must(model.Related[models.Template](&workspace, "templates").First(ctx))
	if template.ApprovedVersionID != nil {
		t.Fatal("the AI app can't approve")
	}
	as := client.ActingAs(&owner)
	as.Get(templatePath(&workspace, &template)).
		AssertProp("draft.number", 2).
		AssertProp("draft.source", "mcp").
		AssertProp("versions.0.token.oauth_client.name", "Claude").
		AssertProp("ai.connected", "Claude")
	as.Get("/w/"+workspace.Slug+"/overview").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("ai_drafts", 1).Etc() }).
		AssertProp("ai_drafts.0.app", "Claude")
	as.PostJSON(templatePath(&workspace, &template)+"/approvals", map[string]any{"version_id": template.DraftVersionID}).AssertRedirectContains(templatePath(&workspace, &template))

	campaign := launchCampaign(t, client, &owner, &workspace, "Winter")
	check(campaigns.Feed(ctx))

	campaign = must(model.Find[models.Campaign](ctx, campaign.ID))
	if campaign.Status != models.CampaignCompleted || campaign.Sent != 2 {
		t.Errorf("campaign = %s, %d sent", campaign.Status, campaign.Sent)
	}
	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 2 || sent[0].Subject != "Winter is here" || !strings.Contains(*sent[0].HTML, "Hello there") {
		t.Errorf("sent = %+v", sent)
	}
}
