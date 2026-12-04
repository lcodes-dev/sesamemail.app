package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

func TestMembersBrowseEventsByTypeAndRecipient(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Viewer)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	_, key := issued(client, &workspace, &user, models.FullScope)
	for _, to := range []string{"a@example.com", "b@example.com"} {
		client.WithToken(key).PostJSON("/v1/send", email(to)).AssertAccepted()
	}
	check(client.Tick("ses.ingest"))
	as := client.ActingAs(&user)
	eventsPath := "/w/" + workspace.Slug + "/events"

	as.Get(eventsPath + "?event_type=delivery").
		AssertInertia("events/Index").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("events.data", 2).Count("counts", 2).Etc() })
	as.Get(eventsPath + "?recipient=A@example.com").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("events.data", 2).Etc() })

	client.WithToken(key).Get("/v1/events?type=delivery&recipient=a@example.com").
		AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.recipient", "a@example.com")
}

func TestFullKeysManageSuppressions(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, full := issued(client, &workspace, &user, models.FullScope)
	_, reader := issued(client, &workspace, &user, models.ReadScope)

	client.WithToken(reader).PostJSON("/v1/suppressions", map[string]any{"email": "a@example.com"}).AssertForbidden()
	client.WithToken(full).PostJSON("/v1/suppressions", map[string]any{"email": "A@example.com"}).AssertOK()
	client.WithToken(reader).Get("/v1/suppressions").AssertJSONPath("data.0.email", "a@example.com")
	client.WithToken(full).Delete("/v1/suppressions/a@example.com").AssertNoContent()

	client.AssertDatabaseEmpty("suppressions")
}

func TestDevelopersSuppressAndReleaseAddresses(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	as := client.ActingAs(&user)
	suppressions := "/w/" + workspace.Slug + "/suppressions"

	as.PostJSON(suppressions, map[string]any{"email": "Someone@Example.com"}).AssertRedirect(suppressions)
	suppression := must(model.Related[models.Suppression](&workspace, "suppressions").First(client.Context()))
	if suppression.Email != "someone@example.com" || suppression.Reason != models.Manual {
		t.Errorf("suppression = %s %s", suppression.Email, suppression.Reason)
	}

	as.Delete(suppressions + "/" + suppression.ID.String()).AssertRedirect(suppressions)
	client.AssertDatabaseEmpty("suppressions")
}

func TestViewersOnlyLookAtSuppressions(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Viewer)
	check(models.Suppress(client.Context(), workspace.ID, "gone@example.com", models.Bounced, "ses", nil))
	as := client.ActingAs(&user)
	suppressions := "/w/" + workspace.Slug + "/suppressions"

	as.Get(suppressions).
		AssertInertia("suppressions/Index").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("suppressions", 1).Etc() }).
		AssertProp("can_manage", false)
	as.PostJSON(suppressions, map[string]any{"email": "a@example.com"}).AssertForbidden()
}

func TestPlatformAdminsSeeEveryRegionsIngest(t *testing.T) {
	client := tests.New(t)
	admin, _, _ := sendingMember(client, models.Owner)
	check(model.Update(client.Context(), &admin, db.Values{"platform_role": models.PlatformOwner}))
	member, _ := tests.Member(client, models.Owner)

	client.ActingAs(&admin).Get("/admin/ingest").
		AssertInertia("admin/Ingest").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 1).Etc() }).
		AssertProp("regions.0.backlog", 0).
		AssertProp("regions.0.dead_letters", 0)
	client.ActingAs(&member).Get("/admin/ingest").AssertNotFound()
}
