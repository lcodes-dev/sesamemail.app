package feature_test

import (
	"testing"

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
}

func TestEventsSayWhichKeySentThroughTheAPI(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.CampaignManager)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	key, plaintext := must2(models.IssueApiKey(client.Context(), &workspace, "Billing service", &user))
	other, _ := issued(client, &workspace, &user)
	client.WithToken(plaintext).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
	check(client.Tick("ses.ingest"))
	as := client.ActingAs(&user)
	eventsPath := "/w/" + workspace.Slug + "/events"

	as.Get(eventsPath).
		AssertProp("events.data.0.message.source", "api").
		AssertProp("events.data.0.message.api_key.name", "Billing service").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("keys", 2).Etc() })
	as.Get(eventsPath + "?source=api&api_key=" + key.ID.String()).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("events.data", 2).Count("counts", 2).Etc() })
	as.Get(eventsPath + "?api_key=" + other.ID.String()).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("events.data", 0).Count("counts", 0).Etc() })
	as.Get(eventsPath + "?source=campaign").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("events.data", 0).Etc() })
	as.Get(eventsPath + "?source=nope").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("events.data", 2).Etc() })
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
		AssertProp("suppressions.data.0.added_by", user.Name).
		AssertProp("suppressions.data.0.note", "Asked not to be emailed")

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
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("suppressions.data", 1).Etc() }).
		AssertProp("can_manage", false)
	as.PostJSON(suppressions, map[string]any{"email": "a@example.com"}).AssertForbidden()
}
