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
	user, workspace, region := sendingMember(client, models.CampaignManager)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	_, key := issued(client, &workspace, &user)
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

func TestKeysManageSuppressions(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, key := issued(client, &workspace, &user)

	client.WithToken(key).PostJSON("/v1/suppressions", map[string]any{"email": "A@example.com"}).AssertOK()
	client.WithToken(key).Get("/v1/suppressions").AssertJSONPath("data.0.email", "a@example.com")
	client.WithToken(key).Delete("/v1/suppressions/a@example.com").AssertNoContent()

	client.AssertDatabaseEmpty("suppressions")
}

func TestCampaignManagersSuppressAndReleaseAddresses(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	as := client.ActingAs(&user)
	suppressions := "/w/" + workspace.Slug + "/suppressions"

	as.PostJSON(suppressions, map[string]any{"email": "Someone@Example.com", "note": "Asked not to be emailed"}).AssertRedirect(suppressions)
	suppression := must(model.Related[models.Suppression](&workspace, "suppressions").First(client.Context()))
	if suppression.Email != "someone@example.com" || suppression.Reason != models.Manual {
		t.Errorf("suppression = %s %s", suppression.Email, suppression.Reason)
	}
	as.Get(suppressions).
		AssertProp("tabs.suppressed", 1).
		AssertProp("suppressions.0.added_by", user.Name).
		AssertProp("suppressions.0.note", "Asked not to be emailed")

	as.Delete(suppressions + "/" + suppression.ID.String()).AssertRedirect(suppressions)
	client.AssertDatabaseEmpty("suppressions")
}

func TestAnAddressIsNeededToSuppress(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/suppressions", map[string]any{"email": ""}).
		AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Enter the address to suppress.")
}

func TestDevelopersOnlyLookAtSuppressions(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	check(models.Suppress(client.Context(), workspace.ID, "gone@example.com", models.Bounced, "ses", models.Origin{}))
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
