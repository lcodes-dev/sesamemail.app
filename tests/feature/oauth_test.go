package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

// The example pair from RFC 7636, appendix B.
const (
	verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	callback  = "https://claude.ai/api/mcp/auth_callback"
)

func register(client *laraveltest.Client) string {
	return client.PostJSON("/oauth/register", map[string]any{"client_name": "Claude", "redirect_uris": []string{callback}}).
		AssertCreated().
		JSON[map[string]any]()["client_id"].(string)
}

// allow allows the app on the consent page and returns the code it gets back.
func allow(t *testing.T, client *laraveltest.Client, user *models.User, clientID string, workspace *models.Workspace) string {
	t.Helper()
	res := client.ActingAs(user).PostJSON("/oauth/authorize", map[string]any{
		"client_id":      clientID,
		"redirect_uri":   callback,
		"code_challenge": challenge,
		"state":          "xyz",
		"workspace":      workspace.Slug,
		"allow":          true,
	})
	location := must(url.Parse(res.Header.Get("Location")))
	if !strings.HasPrefix(location.String(), callback) || location.Query().Get("state") != "xyz" {
		t.Fatalf("redirected to %q", location)
	}

	return location.Query().Get("code")
}

func oauthToken(client *laraveltest.Client, params url.Values) (int, map[string]any) {
	res := client.Post("/oauth/token", params)

	return res.Status, res.JSON[map[string]any]()
}

func exchange(client *laraveltest.Client, clientID, code, verifier string) (int, map[string]any) {
	return oauthToken(client, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {callback},
		"code_verifier": {verifier},
	})
}

func refresh(client *laraveltest.Client, clientID string, refreshToken any) (int, map[string]any) {
	return oauthToken(client, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refreshToken.(string)},
	})
}

func mcpStatus(client *laraveltest.Client, accessToken any) int {
	body := must(json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}))

	return client.WithToken(accessToken.(string)).
		WithHeader("Accept", "application/json, text/event-stream").
		PostBody("/mcp", "application/json", body).Status
}

func authorizeURL(clientID, redirectURI string) string {
	return "/oauth/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"xyz"},
	}.Encode()
}

func TestAppsDiscoverHowToSignIn(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/mcp", map[string]any{}).
		AssertUnauthorized().
		AssertHeaderContains("WWW-Authenticate", "/.well-known/oauth-protected-resource/mcp")

	resource := client.Get("/.well-known/oauth-protected-resource/mcp").AssertOK().JSON[map[string]any]()
	if !strings.HasSuffix(resource["resource"].(string), "/mcp") {
		t.Errorf("resource = %v", resource)
	}
	client.Get("/.well-known/oauth-authorization-server").AssertOK().AssertJSONMatches(func(j *webtest.JSON) {
		j.Equals("issuer", resource["authorization_servers"].([]any)[0]).
			Equals("code_challenge_methods_supported", []any{"S256"}).
			Equals("client_id_metadata_document_supported", true).
			Where[string]("token_endpoint", func(url string) bool { return strings.HasSuffix(url, "/oauth/token") }).
			Where[string]("registration_endpoint", func(url string) bool { return strings.HasSuffix(url, "/oauth/register") }).
			Etc()
	})
}

func TestARegisteredAppSignsInAndCallsMCP(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	clientID := register(client)

	client.ActingAs(&user).Get(authorizeURL(clientID, callback)).
		AssertInertia("oauth/Authorize").
		AssertProp("app", "Claude").
		AssertProp("app_host", "claude.ai").
		AssertProp("workspaces.0.slug", workspace.Slug)

	status, tokens := exchange(client, clientID, allow(t, client, &user, clientID, &workspace), verifier)
	if status != http.StatusOK || tokens["token_type"] != "Bearer" || tokens["expires_in"] != float64(3600) {
		t.Fatalf("token = %d %v", status, tokens)
	}
	if status := mcpStatus(client, tokens["access_token"]); status != http.StatusOK {
		t.Errorf("/mcp = %d", status)
	}

	token := must(model.Related[models.PersonalAccessToken](&user, "personal_access_tokens").First(client.Context()))
	if token.WorkspaceID == nil || *token.WorkspaceID != workspace.ID || token.OauthClientID == nil || token.ExpiresAt == nil {
		t.Errorf("token = %+v", token)
	}
}

func TestCodesNeedTheVerifierTheRedirectAndWorkOnce(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	clientID := register(client)

	code := allow(t, client, &user, clientID, &workspace)
	if status, refused := exchange(client, clientID, code, strings.ReplaceAll(verifier, "d", "e")); status != http.StatusBadRequest || refused["error"] != "invalid_grant" {
		t.Errorf("wrong verifier = %d %v", status, refused)
	}
	if status, _ := exchange(client, clientID, code, verifier); status != http.StatusBadRequest {
		t.Errorf("a code worked twice: %d", status)
	}

	code = allow(t, client, &user, clientID, &workspace)
	status, _ := oauthToken(client, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {"https://claude.ai/elsewhere"},
		"code_verifier": {verifier},
	})
	if status != http.StatusBadRequest {
		t.Errorf("mismatched redirect = %d", status)
	}

	client.ActingAs(&user).Get(authorizeURL(clientID, "https://evil.example/cb")).
		AssertInertia("oauth/Authorize").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Has("error").Etc() })
	client.AssertDatabaseCount("personal_access_tokens", 0)
}

func TestRefreshTokensRotateAndAReusedOneSignsTheAppOut(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	clientID := register(client)
	_, first := exchange(client, clientID, allow(t, client, &user, clientID, &workspace), verifier)

	status, second := refresh(client, clientID, first["refresh_token"])
	if status != http.StatusOK || second["refresh_token"] == first["refresh_token"] {
		t.Fatalf("refresh = %d %v", status, second)
	}
	if mcpStatus(client, first["access_token"]) != http.StatusUnauthorized || mcpStatus(client, second["access_token"]) != http.StatusOK {
		t.Error("the rotated access token still works, or the new one doesn't")
	}

	if status, _ := refresh(client, clientID, first["refresh_token"]); status != http.StatusBadRequest {
		t.Errorf("reused refresh = %d", status)
	}
	if mcpStatus(client, second["access_token"]) != http.StatusUnauthorized {
		t.Error("a reused refresh token didn't sign the app out")
	}
}

func TestADisconnectedAppIsSignedOut(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	clientID := register(client)
	_, tokens := exchange(client, clientID, allow(t, client, &user, clientID, &workspace), verifier)
	connections := "/w/" + workspace.Slug + "/ai-connections"

	client.ActingAs(&user).Get(connections).
		AssertInertia("ai_connections/Index").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("connections", 1).Equals("connections.0.name", "Claude").Etc() })

	app := must(model.Query[models.OauthClient]().First(client.Context()))
	client.ActingAs(&user).Delete(connections + "/" + app.ID.String()).AssertRedirect(connections)
	if mcpStatus(client, tokens["access_token"]) != http.StatusUnauthorized {
		t.Error("a disconnected app can still call /mcp")
	}
	if status, _ := refresh(client, clientID, tokens["refresh_token"]); status != http.StatusBadRequest {
		t.Errorf("refresh after disconnect = %d", status)
	}
}

func TestAppsCanBeKnownByTheirMetadataDocument(t *testing.T) {
	client := tests.New(t)
	user, _ := tests.Member(client, models.Developer)
	clientID := "https://app.example/oauth/client.json"
	documents := httpclienttest.New(client).Respond("app.example/oauth/client.json", httpclienttest.JSON(map[string]any{
		"client_id": clientID, "client_name": "Example", "redirect_uris": []string{"http://localhost/callback"},
	}))

	client.ActingAs(&user).Get(authorizeURL(clientID, "http://localhost:43123/callback")).
		AssertInertia("oauth/Authorize").
		AssertProp("app", "Example")
	documents.AssertSentCount(1)
}

func TestViewersCannotConnectApps(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Viewer)
	clientID := register(client)

	client.ActingAs(&user).PostJSON("/oauth/authorize", map[string]any{
		"client_id":      clientID,
		"redirect_uri":   callback,
		"code_challenge": challenge,
		"workspace":      workspace.Slug,
		"allow":          true,
	}).AssertForbidden()
}
