package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

// withASend is a workspace with one queued send, and the key that sent it.
func withASend(client *laraveltest.Client) (models.Workspace, string) {
	queuetest.New(client)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	_, key := issued(client, &workspace, &user)
	client.WithToken(key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()

	return workspace, key
}

func TestKeysListAndShowMessages(t *testing.T) {
	client := tests.New(t)
	workspace, key := withASend(client)
	message := firstMessage(client, &workspace)
	as := client.WithToken(key)

	as.Get("/v1/messages?state=queued").
		AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.recipients_preview", "a@example.com")
	as.Get("/v1/messages?state=accepted").AssertJSONCount("data", 0)
	as.Get("/v1/messages/"+message.ID.String()).AssertOK().AssertJSONPath("state", "queued")
}

func TestOtherWorkspacesMessagesAreNotFound(t *testing.T) {
	client := tests.New(t)
	workspace, _ := withASend(client)
	message := firstMessage(client, &workspace)
	user, other := tests.Member(client, models.Owner)
	_, theirs := issued(client, &other, &user)
	as := client.WithToken(theirs)

	as.Get("/v1/messages/" + message.ID.String()).AssertNotFound()
	as.Get("/v1/messages").AssertJSONCount("data", 0)
}

func TestDomainsAreListedWithTheirRecords(t *testing.T) {
	client := tests.New(t)
	_, key := withASend(client)

	client.WithToken(key).Get("/v1/domains").
		AssertOK().
		AssertJSONPath("data.0.name", "acme.io").
		AssertJSONPath("data.0.status", "verified")
}

func TestTheAPIIsDocumentedPublicly(t *testing.T) {
	client := tests.New(t)

	client.Get("/v1/openapi.json").AssertOK().AssertJSONPath("info.title", "Sesame API")
	client.Get("/docs/api").AssertInertia("ApiDocs").AssertProp("spec.openapi", "3.1.0")
}

func TestDevelopersCreateKeysShownOnce(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	developers := "/w/" + workspace.Slug + "/developers"
	as := client.ActingAs(&user)

	as.PostJSON("/w/"+workspace.Slug+"/api-keys", map[string]any{"name": "Billing service"}).AssertRedirect(developers)
	as.Get(developers).
		AssertInertia("developers/Show").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("keys", 1).Etc() }).
		AssertProp("keys.0.name", "Billing service")

	key := must(model.Related[models.ApiKey](&workspace, "api_keys").First(client.Context()))
	if len(key.KeyHash) != 64 {
		t.Errorf("key hash = %d", len(key.KeyHash))
	}
}

func TestCampaignManagersCannotCreateKeys(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/api-keys", map[string]any{"name": "Billing service"}).AssertForbidden()

	client.AssertDatabaseEmpty("api_keys")
}

func TestARevokedKeyGets401s(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	key, plaintext := issued(client, &workspace, &user)

	if found := must(models.ActiveApiKey(ctx, plaintext)); found.ID != key.ID {
		t.Errorf("found %s, want %s", found.ID, key.ID)
	}
	if _, err := models.ActiveApiKey(ctx, "ssm_live_wrong_secret"); err == nil {
		t.Error("a wrong secret found a key")
	}
	client.WithToken(plaintext).Get("/v1/messages").AssertOK()

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/api-keys/" + key.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/developers")

	if _, err := models.ActiveApiKey(ctx, plaintext); err == nil {
		t.Error("a revoked key was found")
	}
	client.WithToken(plaintext).Get("/v1/messages").AssertUnauthorized()
}

func TestOtherWorkspacesKeysAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	owner, other := tests.Member(client, models.Owner)
	theirs, _ := issued(client, &other, &owner)

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/api-keys/" + theirs.ID.String()).AssertNotFound()
}
