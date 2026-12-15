package feature_test

import (
	"maps"
	"slices"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

func TestTheAPIIsDocumentedPublicly(t *testing.T) {
	client := tests.New(t)

	spec := client.Get("/v1/openapi.json").AssertOK().AssertJSONPath("info.title", "Sesame API").JSON[struct {
		Paths map[string]map[string]any `json:"paths"`
	}]()
	want := []string{"/contacts", "/contacts/{email}", "/lists", "/lists/{list}", "/send"}
	if got := slices.Sorted(maps.Keys(spec.Paths)); !slices.Equal(got, want) {
		t.Errorf("openapi paths = %v, want %v", got, want)
	}
	if got := slices.Sorted(maps.Keys(spec.Paths["/send"])); !slices.Equal(got, []string{"post"}) {
		t.Errorf("/send methods = %v, want [post]", got)
	}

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
	client.WithToken(plaintext).PostJSON("/v1/send", map[string]any{}).AssertUnprocessable()

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/api-keys/" + key.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/developers")

	if _, err := models.ActiveApiKey(ctx, plaintext); err == nil {
		t.Error("a revoked key was found")
	}
	client.WithToken(plaintext).PostJSON("/v1/send", map[string]any{}).AssertUnauthorized()
}

func TestOtherWorkspacesKeysAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	owner, other := tests.Member(client, models.Owner)
	theirs, _ := issued(client, &other, &owner)

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/api-keys/" + theirs.ID.String()).AssertNotFound()
}
