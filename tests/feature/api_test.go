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

// withASend is a workspace with one queued send, and a read key for it.
func withASend(client *laraveltest.Client) (models.Workspace, string) {
	queuetest.New(client)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	_, sender := issued(client, &workspace, &user, models.SendScope)
	client.WithToken(sender).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
	_, reader := issued(client, &workspace, &user, models.ReadScope)

	return workspace, reader
}

func TestReadKeysListAndShowMessages(t *testing.T) {
	client := tests.New(t)
	workspace, reader := withASend(client)
	message := firstMessage(client, &workspace)
	as := client.WithToken(reader)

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
	_, theirs := issued(client, &other, &user, models.FullScope)
	as := client.WithToken(theirs)

	as.Get("/v1/messages/" + message.ID.String()).AssertNotFound()
	as.Get("/v1/messages").AssertJSONCount("data", 0)
}

func TestSendOnlyKeysCannotRead(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, sender := issued(client, &workspace, &user, models.SendScope)

	client.WithToken(sender).Get("/v1/messages").AssertForbidden().AssertJSONPath("error.code", "scope")
}

func TestDomainsAreListedWithTheirRecords(t *testing.T) {
	client := tests.New(t)
	_, reader := withASend(client)

	client.WithToken(reader).Get("/v1/domains").
		AssertOK().
		AssertJSONPath("data.0.name", "acme.io").
		AssertJSONPath("data.0.status", "verified")
}

func TestTheAPIIsDocumentedPublicly(t *testing.T) {
	client := tests.New(t)

	client.Get("/v1/openapi.json").AssertOK().AssertJSONPath("info.title", "Sesame API")
	client.Get("/docs/api").AssertInertia("ApiDocs").AssertProp("spec.openapi", "3.1.0")
}

func TestDevelopersCreateSendOnlyKeysShownOnce(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	keys := "/w/" + workspace.Slug + "/api-keys"

	as := client.ActingAs(&user)

	as.PostJSON(keys, map[string]any{"name": "Billing service"}).AssertRedirect(keys)
	as.Get(keys).
		AssertInertia("api_keys/Index").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("keys", 1).Etc() })

	key := must(model.Related[models.ApiKey](&workspace, "api_keys").First(client.Context()))
	if key.Scope != models.SendScope || len(key.KeyHash) != 64 {
		t.Errorf("key = %s %d", key.Scope, len(key.KeyHash))
	}
}

func TestViewersCannotCreateKeys(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Viewer)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/api-keys", map[string]any{"name": "Billing service"}).AssertForbidden()

	client.AssertDatabaseEmpty("api_keys")
}

func TestAKeyIsFoundByItsPlaintextUntilItIsRevoked(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	key, plaintext := issued(client, &workspace, &user, models.FullScope)

	if found := must(models.ActiveApiKey(ctx, plaintext)); found.ID != key.ID {
		t.Errorf("found %s, want %s", found.ID, key.ID)
	}
	if _, err := models.ActiveApiKey(ctx, "ssm_live_wrong_secret"); err == nil {
		t.Error("a wrong secret found a key")
	}

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/api-keys/" + key.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/api-keys")

	if _, err := models.ActiveApiKey(ctx, plaintext); err == nil {
		t.Error("a revoked key was found")
	}
}

func TestOtherWorkspacesKeysAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	owner, other := tests.Member(client, models.Owner)
	theirs, _ := issued(client, &other, &owner, models.SendScope)

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/api-keys/" + theirs.ID.String()).AssertNotFound()
}

func TestBYOWorkspacesSeeTheirSMTPHostsAndConfigurationSets(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.Developer)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/direct-sending").
		AssertInertia("direct_sending/Show").
		AssertProp("regions.0.smtp_host", "email-smtp.eu-west-1.amazonaws.com").
		AssertProp("regions.0.configuration_set", "sesame-"+workspace.Slug)
}

func TestTenantWorkspacesHaveNoDirectSending(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.TenantMember(client, models.Developer)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/direct-sending").AssertNotFound()
}
