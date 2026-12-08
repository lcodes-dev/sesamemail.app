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
	check(client.Tick("ses.ingest"))
}

func TestTheOverviewAddsUpEveryWorkspacesSending(t *testing.T) {
	client := tests.New(t)
	busyWorkspace(client)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).Get("/admin").
		AssertInertia("admin/Overview").
		AssertProp("stats.sent.total", 2).
		AssertProp("stats.bounced.total", 1).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("workspaces", 1).Count("ingest", 1).Etc() }).
		AssertProp("workspaces.0.sent", 2).
		AssertProp("workspaces.0.bounced", 1).
		AssertProp("ingest.0.waiting", 0)
	member, _ := tests.Member(client, models.Owner)
	client.ActingAs(&member).Get("/admin").AssertNotFound()
}

func TestIngestShowsEveryRegion(t *testing.T) {
	client := tests.New(t)
	sendingMember(client, models.Owner)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).Get("/admin/ingest").
		AssertInertia("admin/Ingest").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 1).Etc() }).
		AssertProp("regions.0.waiting", 0).
		AssertProp("regions.0.dead_letters", 0)
	client.ActingAs(&admin).Get("/admin/settings").AssertRedirect("/admin/ingest")
}

func TestOwnersReplayDeadLetters(t *testing.T) {
	client := tests.New(t)
	_, _, region := sendingMember(client, models.Owner)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)
	support := tests.PlatformAdmin(client, models.PlatformSupport)
	replay := map[string]any{"connection_region_id": region.ConnectionRegionID}

	client.ActingAs(&support).PostJSON("/admin/dead-letter-replays", replay).AssertForbidden()
	client.ActingAs(&admin).PostJSON("/admin/dead-letter-replays", replay).AssertRedirect("/admin/ingest")
	if calls := tests.FakeAWS(client).CallsTo("sqs:StartMessageMoveTask"); calls != 1 {
		t.Errorf("calls = %d", calls)
	}
}
