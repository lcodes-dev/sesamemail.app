package feature_test

import (
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestGuestsCannotOpenAWorkspace(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace)

	client.GetJSON("/w/" + workspace.Slug).AssertUnauthorized()
}

func TestUsersWithoutAWorkspaceAreToldSo(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("NoWorkspace")
}

func TestHomeOpensTheFirstWorkspaceByName(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	for _, name := range []string{"Zeta", "Acme"} {
		workspace := client.Create(factories.Workspace, func(w *models.Workspace) { w.Name, w.Slug = name, models.NewSlug(name) })
		client.Create(factories.Membership.For("user", &user).For("workspace", &workspace))
	}
	acme := must(model.Query[models.Workspace]().WhereEq("name", "Acme").First(client.Context()))

	client.ActingAs(&user).Get("/").AssertRedirect("/w/" + acme.Slug)
}

func TestConnectedWorkspacesSeeACardPerRegion(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")

	client.ActingAs(&user).Get("/w/"+workspace.Slug).
		AssertInertia("Dashboard").
		AssertProp("connection.status", "ready").
		AssertProp("first_run", true).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 1).Etc() }).
		AssertProp("regions.0.region", "eu-west-1").
		AssertProp("regions.0.status", "active").
		AssertProp("regions.0.access", "production").
		AssertProp("regions.0.max_24h", 50_000)
}

func TestFailedWiringIsReportedOnTheDashboard(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
		c.WorkspaceID = &workspace.ID
		c.Status = models.ConnectionReady
	})
	check(model.Create(client.Context(), &models.ConnectionRegion{
		AwsConnectionID: connection.ID,
		Region:          "eu-west-1",
		Status:          models.RegionSandbox,
		WiringStatus:    models.WiringFailed,
		WiringError:     new("access denied — add sns:CreateTopic to the IAM policy"),
	}))

	client.ActingAs(&user).Get("/w/"+workspace.Slug).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 0).Etc() }).
		AssertProp("problems", []string{"eu-west-1: access denied — add sns:CreateTopic to the IAM policy"})
}

func TestTheDashboardListsSendersSoUnverifiedOnesNeedAttention(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	tests.Identity(client, &region, models.EmailIdentity, "hello@acme.io")

	client.ActingAs(&user).Get("/w/"+workspace.Slug).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("identities", 1).Etc() }).
		AssertProp("workspace.unverified_senders", 1).
		AssertProp("identities.0.name", "hello@acme.io").
		AssertProp("identities.0.kind", "email").
		AssertProp("identities.0.status", "pending")
}

func TestTheDashboardCountsTheLastDaysEvents(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	_, key := issued(client, &workspace, &user)
	for _, to := range []string{"a@example.com", "bounce@example.com"} {
		client.WithToken(key).PostJSON("/v1/send", email(to)).AssertAccepted()
	}
	check(client.Tick("ses.ingest"))

	client.ActingAs(&user).Get("/w/"+workspace.Slug).
		AssertProp("first_run", false).
		AssertProp("stats.sent.total", 2).
		AssertProp("stats.sent.before", 0).
		AssertProp("stats.delivered.total", 1).
		AssertProp("stats.bounced.total", 1).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("stats.sent.hourly", 24).Count("latest_events", 4).Etc() })
}

func TestTheAdminOverviewCountsWorkspacesAndUsers(t *testing.T) {
	client := tests.New(t)
	tests.Member(client, models.Owner)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).Get("/admin").
		AssertInertia("admin/Overview").
		AssertProp("workspaces", 1).
		AssertProp("users", 2)
}
