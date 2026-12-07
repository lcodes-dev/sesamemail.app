package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

func TestEditorsCreateWorkspaceTokensShownOnce(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	tokens := "/w/" + workspace.Slug + "/access-tokens"
	as := client.ActingAs(&user)

	developers := "/w/" + workspace.Slug + "/developers"
	as.PostJSON(tokens, map[string]any{"name": "Claude Code", "this_workspace_only": true, "can_edit": true}).AssertRedirect(developers)
	as.Get(developers).
		AssertInertia("developers/Show").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("tokens", 1).Etc() })

	token := must(model.Related[models.PersonalAccessToken](&user, "personal_access_tokens").First(client.Context()))
	if token.WorkspaceID == nil || *token.WorkspaceID != workspace.ID || !token.Can(models.TemplatesWrite) {
		t.Errorf("token = %v %v", token.WorkspaceID, token.Abilities.V)
	}
}

func TestSupportStaffOnlyGetReadTokens(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Viewer)
	tokens := "/w/" + workspace.Slug + "/access-tokens"
	as := client.ActingAs(&user)

	as.PostJSON(tokens, map[string]any{"name": "Peek", "can_edit": true}).AssertForbidden()
	as.PostJSON(tokens, map[string]any{"name": "Peek", "can_edit": false}).AssertRedirect("/w/" + workspace.Slug + "/developers")

	token := must(model.Related[models.PersonalAccessToken](&user, "personal_access_tokens").First(client.Context()))
	if token.WorkspaceID != nil || token.Can(models.TemplatesWrite) || !token.Can(models.TemplatesRead) {
		t.Errorf("token = %v %v", token.WorkspaceID, token.Abilities.V)
	}
}

func TestATokenIsFoundUntilItExpiresOrIsRevoked(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	read := []models.Ability{models.TemplatesRead}

	token, plaintext := must2(models.IssueAccessToken(ctx, &user, "CLI", nil, read))
	if found := must(models.ActiveAccessToken(ctx, plaintext)); found.ID != token.ID {
		t.Errorf("found %s, want %s", found.ID, token.ID)
	}
	if _, err := models.ActiveAccessToken(ctx, "ssm_pat_wrong_secret"); err == nil {
		t.Error("a wrong secret found a token")
	}
	check(model.Update(ctx, &token, db.Values{"expires_at": date.Now(ctx).Add(time.Minute)}))
	client.Travel(2 * time.Minute)
	if _, err := models.ActiveAccessToken(client.Context(), plaintext); err == nil {
		t.Error("an expired token was found")
	}

	other, plaintext := must2(models.IssueAccessToken(ctx, &user, "CI", nil, read))
	tokens := "/w/" + workspace.Slug + "/access-tokens"
	client.ActingAs(&user).Delete(tokens + "/" + other.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/developers")
	if _, err := models.ActiveAccessToken(ctx, plaintext); err == nil {
		t.Error("a revoked token was found")
	}
}

func TestOtherPeoplesTokensAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	someone, _ := tests.Member(client, models.Owner)
	theirs, _ := must2(models.IssueAccessToken(client.Context(), &someone, "Theirs", nil, []models.Ability{models.TemplatesRead}))
	tokens := "/w/" + workspace.Slug + "/access-tokens"
	as := client.ActingAs(&user)

	as.Delete(tokens + "/" + theirs.ID.String()).AssertNotFound()
	as.Get("/w/" + workspace.Slug + "/developers").AssertInertiaMatches(func(p *webtest.JSON) { p.Count("tokens", 0).Etc() })
}

func TestTheOldTokensAndAIAppsPagesRedirectToDevelopers(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&user)

	for _, path := range []string{"access-tokens", "ai-connections"} {
		as.Get("/w/" + workspace.Slug + "/" + path).AssertRedirect("/w/" + workspace.Slug + "/developers")
	}
}
