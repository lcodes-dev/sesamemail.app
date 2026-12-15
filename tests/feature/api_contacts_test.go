package feature_test

import (
	"net/http"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/audience"
	"app/models"
	"app/tests"
)

func TestTheAPIManagesLists(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)

	api.PostJSON("/v1/lists", map[string]any{"name": "Product news", "double_opt_in": true}).
		AssertUnprocessable().
		AssertJSONPath("error.code", "validation")
	api.PostJSON("/v1/lists", map[string]any{"name": "Product news", "double_opt_in": true, "from_address": "News@Acme.io"}).
		AssertCreated().
		AssertJSONPath("from_address", "news@acme.io").
		AssertJSONPath("subscribed_count", 0)
	list := must(model.Related[models.ContactList](&workspace, "contact_lists").First(client.Context()))
	path := "/v1/lists/" + list.ID.String()

	api.PatchJSON(path, map[string]any{"name": "Updates"}).
		AssertOK().
		AssertJSONPath("name", "Updates").
		AssertJSONPath("double_opt_in", true)
	api.PatchJSON(path, map[string]any{"from_address": nil}).AssertUnprocessable()
	api.Get("/v1/lists").AssertOK().AssertJSONPath("data.0.name", "Updates")

	api.Delete(path).AssertNoContent()
	api.Get(path).AssertNotFound().AssertJSONPath("error.code", "not_found")
}

func TestTheAPIKeepsListsThatCampaignsUsed(t *testing.T) {
	client := tests.New(t)
	setup := setupCampaign(client)
	setup.draft(client)
	_, key := issued(client, &setup.workspace, &setup.owner)

	client.WithToken(key).Delete("/v1/lists/"+setup.list.ID.String()).
		AssertStatus(http.StatusConflict).
		AssertJSONPath("error.code", "list_in_use")
}

func TestTheAPIUpsertsContactsByEmail(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	news := newList(client, &workspace, false)
	digest := newList(client, &workspace, true)
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)
	path := "/v1/contacts/cy@example.com"

	api.PutJSON(path, map[string]any{
		"name":       "Cy",
		"attributes": map[string]any{"plan": "pro", "city": "Turin"},
		"lists":      map[string]any{news.ID.String(): "subscribed", digest.ID.String(): "subscribed"},
		"consent":    map[string]any{"ip": "203.0.113.9", "source": "signup"},
	}).
		AssertCreated().
		AssertJSONPath("email", "cy@example.com").
		AssertJSONPath("attributes.plan", "pro")
	if status := statusOn(client, &news, "cy@example.com"); status != models.MemberSubscribed {
		t.Errorf("news = %s", status)
	}
	if status := statusOn(client, &digest, "cy@example.com"); status != models.MemberPending {
		t.Errorf("digest = %s", status)
	}

	api.PutJSON("/v1/contacts/CY@example.com", map[string]any{"attributes": map[string]any{"city": nil}}).
		AssertOK().
		AssertJSONPath("name", "Cy").
		AssertJSONPath("attributes.plan", "pro").
		AssertJSONMissingPath("attributes.city")
	api.Get(path).AssertOK().AssertJSONCount("lists", 2)

	consent := must(model.Query[models.ConsentRecord]().WhereEq("list_id", news.ID).First(client.Context()))
	if consent.Kind != models.ConsentAPI || consent.IP == nil || *consent.IP != "203.0.113.9" {
		t.Errorf("consent = %s %v", consent.Kind, consent.IP)
	}
}

func TestTheAPIOnlyResubscribesWithAttestedConsent(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, false)
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)
	path := "/v1/contacts/cy@example.com"
	subscribe := map[string]any{list.ID.String(): "subscribed"}

	api.PutJSON(path, map[string]any{"lists": subscribe}).AssertCreated()
	api.PutJSON(path, map[string]any{"lists": map[string]any{list.ID.String(): "unsubscribed"}}).
		AssertOK().
		AssertJSONPath("lists.0.status", "unsubscribed")

	api.PutJSON(path, map[string]any{"lists": subscribe}).
		AssertStatus(http.StatusConflict).
		AssertJSONPath("error.code", "unsubscribed")
	if status := statusOn(client, &list, "cy@example.com"); status != models.MemberUnsubscribed {
		t.Errorf("status = %s", status)
	}

	api.PutJSON(path, map[string]any{"lists": subscribe, "consent": map[string]any{"attested": true}}).
		AssertOK().
		AssertJSONPath("lists.0.status", "subscribed")
}

func TestTheAPIRefusesListsOfOtherWorkspaces(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, other := tests.Member(client, models.Owner)
	theirs := newList(client, &other, false)
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)

	api.PutJSON("/v1/contacts/cy@example.com", map[string]any{"lists": map[string]any{theirs.ID.String(): "subscribed"}}).
		AssertUnprocessable()
	api.Get("/v1/lists/" + theirs.ID.String()).AssertNotFound()
	client.AssertDatabaseEmpty("contacts")
}

func TestTheAPIFiltersContactsByList(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, false)
	join(client, &list, "ana@example.com")
	bo := join(client, &list, "bo@example.com")
	check(audience.Unsubscribe(client.Context(), &list, &bo, audience.Consent{Kind: models.ConsentUnsubscribed}))
	must2(audience.Upsert(client.Context(), workspace.ID, audience.NewMember{Email: "cy@example.com"}))
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)

	api.Get("/v1/contacts").AssertOK().AssertJSONCount("data", 3)
	api.Get("/v1/contacts?list_id="+list.ID.String()).AssertOK().AssertJSONCount("data", 2)
	api.Get("/v1/contacts?list_id="+list.ID.String()+"&status=subscribed").
		AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.email", "ana@example.com")
}

func TestTheAPIErasesContactsButKeepsSuppressions(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, false)
	join(client, &list, "cy@example.com")
	check(models.Suppress(client.Context(), workspace.ID, "cy@example.com", models.Manual, "test", models.Origin{}))
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)

	api.Delete("/v1/contacts/cy@example.com").AssertNoContent()
	api.Delete("/v1/contacts/cy@example.com").AssertNoContent()

	client.AssertDatabaseEmpty("contacts")
	client.AssertDatabaseEmpty("consent_records")
	client.AssertDatabaseEmpty("list_members")
	client.AssertDatabaseHas("suppressions", map[string]any{"email": "cy@example.com"})
}

func TestTheContactsAPINeedsMarketing(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanSend)
	_, key := issued(client, &workspace, &owner)

	client.WithToken(key).PutJSON("/v1/contacts/cy@example.com", map[string]any{}).
		AssertStatus(http.StatusPaymentRequired).
		AssertJSONPath("error.code", "plan_required")
}
