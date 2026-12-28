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

	return must(models.MemberStatusOf(client.Context(), list, contact.ID))
}

func listsPath(workspace *models.Workspace) string {
	return "/w/" + workspace.Slug + "/contact-lists"
}

func listPath(workspace *models.Workspace, list *models.ContactList) string {
	return listsPath(workspace) + "/" + list.ID.String()
}

func TestCampaignManagersCreateListsWithAVerifiedSender(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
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

func TestNewMembersOfADoubleOptInListWaitForConfirmation(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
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

func TestMembersSeeAndManageLists(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	list := newList(client, &workspace, false)
	as := client.ActingAs(&user)

	as.Get(listsPath(&workspace)).
		AssertInertia("contact_lists/Index").
		AssertProp("lists.0.name", "News")
	as.Get(listPath(&workspace, &list)).AssertInertia("contact_lists/Show")
	as.PostJSON(listPath(&workspace, &list)+"/contacts", map[string]any{"email": "a@example.com"}).
		AssertRedirectContains(listPath(&workspace, &list))
	as.Delete(listPath(&workspace, &list)).AssertRedirect(listsPath(&workspace))
}

func TestOtherWorkspacesListsAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, other := tests.Member(client, models.Owner)
	theirs := newList(client, &other, false)

	client.ActingAs(&user).Get(listsPath(&workspace) + "/" + theirs.ID.String()).AssertNotFound()
}

func TestAListMadeInPlaceStaysOnThePage(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	page := "/w/" + workspace.Slug + "/campaigns"

	client.ActingAs(&user).From(page).PostJSON(listsPath(&workspace), map[string]any{"name": "News", "double_opt_in": true, "from_address": "news@acme.io", "in_place": true}).
		AssertRedirect(page)
}

func TestPeopleOnAListAreFoundByNameAndSegment(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	for _, member := range []audience.NewMember{{Email: "new_one@example.com", Name: "Nadia"}, {Email: "newXone@example.com", Name: "Noor"}} {
		must2(audience.Subscribe(ctx, &s.list, member, audience.Consent{Kind: models.ConsentAdmin, Attested: true}))
	}
	segment := models.Segment{WorkspaceID: s.workspace.ID, ListID: s.list.ID, Name: "Noor", Filter: db.NewJSON(models.Filter{
		Match: "all", Conditions: []models.Condition{{Field: "name", Op: "is", Value: "Noor"}},
	})}
	check(model.Create(ctx, &segment))
	page := client.ActingAs(&s.owner)
	for query, want := range map[string]string{
		"?q=nadia": "new_one@example.com", "?q=new_one": "new_one@example.com", "?segment=" + segment.ID.String(): "newxone@example.com",
	} {
		page.Get(listPath(&s.workspace, &s.list)+query).AssertPropCount("members.data", 1).AssertProp("members.data.0.email", want)
	}
}
