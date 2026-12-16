package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/models"
	"app/tests"
	"app/workflows"
)

// busyWorkspace is a workspace that sent to two recipients, one of whom bounced.
func busyWorkspace(client *laraveltest.Client) {
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	region := tests.SendingRegion(client, &workspace, "eu-west-1")
	domain := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	check(model.Update(ctx, &domain, db.Values{"status": models.IdentityVerified}))
	_, key := issued(client, &workspace, &user)
	for _, to := range []string{"a@example.com", "bounce@example.com"} {
		client.WithToken(key).PostJSON("/v1/send", email(to)).AssertAccepted()
	}
	deliverEvents(client)
}

func TestTheOverviewAddsUpEveryWorkspacesSending(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))
	busyWorkspace(client)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).Get("/admin").
		AssertInertia("admin/Overview").
		AssertProp("stats.sent.total", 2).
		AssertProp("stats.bounced.total", 1).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("workspaces", 1).Count("ingest", 1).Etc() }).
		AssertProp("workspaces.0.sent", 2).
		AssertProp("workspaces.0.bounced", 1).
		AssertProp("ingest.0.wiring_status", "ready")
	member, _ := tests.Member(client, models.Owner)
	client.ActingAs(&member).Get("/admin").AssertNotFound()
}

func TestIngestShowsEveryRegion(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))
	sendingMember(client, models.Owner)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).Get("/admin/ingest").
		AssertInertia("admin/Ingest").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 1).Etc() }).
		AssertProp("regions.0.wiring_status", "ready")
	client.ActingAs(&admin).Get("/admin/settings").AssertRedirect("/admin/ingest")
}

func TestTheAdminConsoleIsHiddenWhenSaasIsOff(t *testing.T) {
	client := tests.New(t)
	sendingMember(client, models.Owner)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).Get("/").AssertOK().AssertInertia("NoWorkspace")
	client.ActingAs(&admin).Get("/admin").AssertNotFound()
	client.ActingAs(&admin).Get("/admin/ingest").AssertNotFound()
}

func TestSettingsAwsShowsWorkspaceIngest(t *testing.T) {
	client := tests.New(t)
	owner, workspace, _ := sendingMember(client, models.Owner)

	page := client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/settings/aws").
		AssertInertia("settings/Aws").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("ingest", 1).Etc() }).
		AssertProp("ingest.0.wiring_status", "ready")
	if page.Prop[any]("drops") == nil {
		t.Error("drops = nil, want non-nil slice when SAAS_ENABLED is false")
	}
}

func TestSettingsAwsHidesGlobalDropsInSaas(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))
	owner, workspace, _ := sendingMember(client, models.Owner)

	page := client.ActingAs(&owner).Get("/w/" + workspace.Slug + "/settings/aws").
		AssertInertia("settings/Aws").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("ingest", 1).Etc() })
	if page.Prop[any]("drops") != nil {
		t.Errorf("drops = %v, want nil when SAAS_ENABLED is true", page.Prop[any]("drops"))
	}
}
