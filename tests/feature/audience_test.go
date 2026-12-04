package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/audience"
	"app/models"
	"app/tests"
)

func newList(client *laraveltest.Client, workspace *models.Workspace, doubleOptIn bool) models.ContactList {
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News", DoubleOptIn: doubleOptIn, FromAddress: new("news@acme.io")}
	check(model.Create(client.Context(), &list))

	return list
}

func statusOn(client *laraveltest.Client, list *models.ContactList, email string) models.MemberStatus {
	contact, err := model.Query[models.Contact]().WhereEq("workspace_id", list.WorkspaceID).WhereEq("email", email).First(client.Context())
	if db.IsNotFound(err) {
		return ""
	}
	check(err)

	return must(audience.MemberStatusOf(client.Context(), list, contact.ID))
}

func listsPath(workspace *models.Workspace) string {
	return "/w/" + workspace.Slug + "/contact-lists"
}

func listPath(workspace *models.Workspace, list *models.ContactList) string {
	return listsPath(workspace) + "/" + list.ID.String()
}

func TestCampaignManagersCreateListsWithAVerifiedSender(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	as := client.ActingAs(&user)

	as.PostJSON(listsPath(&workspace), map[string]any{"name": "News", "double_opt_in": true, "from_address": "nobody@elsewhere.io"}).
		AssertInvalid("from_address")
	as.PostJSON(listsPath(&workspace), map[string]any{"name": "News", "double_opt_in": true}).AssertInvalid("from_address")
	as.PostJSON(listsPath(&workspace), map[string]any{"name": "News", "double_opt_in": true, "from_address": "News@Acme.io"}).
		AssertRedirectContains(listsPath(&workspace) + "/")

	list := must(model.Related[models.ContactList](&workspace, "contact_lists").First(client.Context()))
	if list.FromAddress == nil || *list.FromAddress != "news@acme.io" || !list.DoubleOptIn {
		t.Errorf("list = %v %v", list.FromAddress, list.DoubleOptIn)
	}
}

func TestTenantListsAlwaysAskToConfirm(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.TenantMember(client, models.Owner)

	client.ActingAs(&user).PostJSON(listsPath(&workspace), map[string]any{"name": "News", "double_opt_in": false}).
		AssertInvalid("double_opt_in")
}

func TestNewMembersOfADoubleOptInListWaitForConfirmation(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	list := newList(client, &workspace, true)
	as := client.ActingAs(&user)

	as.PostJSON(listPath(&workspace, &list)+"/contacts", map[string]any{"email": "Ana@Example.com", "name": "Ana"}).
		AssertRedirect(listPath(&workspace, &list))
	if status := statusOn(client, &list, "ana@example.com"); status != models.MemberPending {
		t.Errorf("status = %s", status)
	}
	if count := must(model.Query[models.ConsentRecord]().Count(client.Context())); count != 0 {
		t.Errorf("consent records = %d", count)
	}

	as.PostJSON(listPath(&workspace, &list)+"/contacts", map[string]any{"email": "ana@example.com", "attested": true}).
		AssertRedirect(listPath(&workspace, &list))
	if status := statusOn(client, &list, "ana@example.com"); status != models.MemberSubscribed {
		t.Errorf("status = %s", status)
	}
	consent := must(model.Query[models.ConsentRecord]().First(client.Context()))
	if consent.Kind != models.ConsentAdmin || consent.ListID == nil || *consent.ListID != list.ID {
		t.Errorf("consent = %s %v", consent.Kind, consent.ListID)
	}

	contact := must(model.Related[models.Contact](&workspace, "contacts").First(client.Context()))
	if contact.Name == nil || *contact.Name != "Ana" {
		t.Errorf("name = %v", contact.Name)
	}
}

func TestSingleOptInListsSubscribeStraightAway(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, false)
	as := client.ActingAs(&user)

	as.PostJSON(listPath(&workspace, &list)+"/contacts", map[string]any{"email": "bo@example.com"}).AssertRedirect(listPath(&workspace, &list))
	if status := statusOn(client, &list, "bo@example.com"); status != models.MemberSubscribed {
		t.Errorf("status = %s", status)
	}

	contact := must(model.Related[models.Contact](&workspace, "contacts").First(client.Context()))
	as.Delete(listPath(&workspace, &list) + "/contacts/" + contact.ID.String()).AssertRedirect(listPath(&workspace, &list))
	if status := statusOn(client, &list, "bo@example.com"); status != "" {
		t.Errorf("status = %s", status)
	}
	if count := must(model.Related[models.Contact](&workspace, "contacts").Count(client.Context())); count != 1 {
		t.Errorf("contacts = %d", count)
	}
}

func TestViewersSeeListsButCannotChangeThem(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Viewer)
	list := newList(client, &workspace, false)
	as := client.ActingAs(&user)

	as.Get(listsPath(&workspace)).
		AssertInertia("contact_lists/Index").
		AssertProp("lists.0.name", "News").
		AssertProp("can_edit", false)
	as.Get(listPath(&workspace, &list)).AssertInertia("contact_lists/Show")
	as.PostJSON(listPath(&workspace, &list)+"/contacts", map[string]any{"email": "a@example.com"}).AssertForbidden()
	as.Delete(listPath(&workspace, &list)).AssertForbidden()
}

func TestOtherWorkspacesListsAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, other := tests.Member(client, models.Owner)
	theirs := newList(client, &other, false)

	client.ActingAs(&user).Get(listsPath(&workspace) + "/" + theirs.ID.String()).AssertNotFound()
}

func TestTheAPIListsAndUpsertsContacts(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	_, full := issued(client, &workspace, &user, models.FullScope)
	_, reader := issued(client, &workspace, &user, models.ReadScope)
	path := "/v1/lists/" + list.ID.String() + "/contacts"

	client.WithToken(reader).PostJSON(path, map[string]any{"email": "cy@example.com"}).AssertForbidden()
	client.WithToken(full).PostJSON(path, map[string]any{"email": "cy@example.com", "attributes": map[string]any{"plan": "pro"}}).
		AssertOK().
		AssertJSONPath("status", "pending")
	client.WithToken(full).PostJSON(path, map[string]any{
		"email":      "cy@example.com",
		"attributes": map[string]any{"city": "Turin"},
		"consent":    map[string]any{"attested": true, "ip": "203.0.113.9", "source": "signup form"},
	}).
		AssertOK().
		AssertJSONPath("status", "subscribed").
		AssertJSONPath("contact.attributes.plan", "pro").
		AssertJSONPath("contact.attributes.city", "Turin")
	consent := must(model.Query[models.ConsentRecord]().First(client.Context()))
	if consent.Kind != models.ConsentAPI || consent.IP == nil || *consent.IP != "203.0.113.9" {
		t.Errorf("consent = %s %v", consent.Kind, consent.IP)
	}

	client.WithToken(reader).Get("/v1/lists").
		AssertOK().
		AssertJSONPath("data.0.name", "News").
		AssertJSONPath("data.0.contacts_count", 1)

	client.WithToken(full).Delete(path + "/CY@example.com").AssertNoContent()
	if status := statusOn(client, &list, "cy@example.com"); status != "" {
		t.Errorf("status = %s", status)
	}
}

func TestTheAPINeverReachesOtherWorkspacesLists(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, other := tests.Member(client, models.Owner)
	theirs := newList(client, &other, false)
	_, full := issued(client, &workspace, &user, models.FullScope)

	client.WithToken(full).PostJSON("/v1/lists/"+theirs.ID.String()+"/contacts", map[string]any{"email": "a@example.com"}).AssertNotFound()
}
