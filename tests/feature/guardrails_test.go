package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/ses/sending"
	"app/tests"
)

// sender is a workspace with a sending region in eu-west-1.
func sender(client *laraveltest.Client) models.Workspace {
	workspace := client.Create(factories.Workspace)
	tests.SendingRegion(client, &workspace, "eu-west-1")

	return workspace
}

// week records a workspace's last seven days of sends in usage_daily.
func week(client *laraveltest.Client, workspace *models.Workspace, sent, bounced, complained int) {
	for metric, count := range map[string]int{"sent": sent, "bounced": bounced, "complained": complained} {
		_, err := db.Exec(client.Context(), `insert into usage_daily (workspace_id, region, day, metric, count) values (?, 'eu-west-1', ?, ?, ?)`,
			workspace.ID, date.Of(date.Now(client.Context())), metric, count)
		check(err)
	}
}

func workspaceNow(client *laraveltest.Client, workspace models.Workspace) models.Workspace {
	return must(model.Find[models.Workspace](client.Context(), workspace.ID))
}

func TestAWorkspaceOverTheBounceGuardrailIsPaused(t *testing.T) {
	client := tests.New(t)
	workspace := sender(client)
	week(client, &workspace, 1000, 78, 0)

	check(sending.PauseUnhealthy(client.Context()))

	workspace = workspaceNow(client, workspace)
	if workspace.SendingStatus != models.Paused || !strings.HasPrefix(*workspace.StatusNote, "Auto-paused ") ||
		!strings.HasSuffix(*workspace.StatusNote, "bounce rate 7.8% exceeded the 5% guardrail") {
		t.Errorf("workspace = %s %q", workspace.SendingStatus, *workspace.StatusNote)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "workspace.paused", "actor_type": models.ActorSystem, "workspace_id": workspace.ID})
}

func TestComplaintsPauseToo(t *testing.T) {
	client := tests.New(t)
	workspace := sender(client)
	week(client, &workspace, 1000, 0, 2)

	check(sending.PauseUnhealthy(client.Context()))

	if note := workspaceNow(client, workspace).StatusNote; !strings.HasSuffix(*note, "complaint rate 0.2% exceeded the 0.1% guardrail") {
		t.Errorf("note = %q", *note)
	}
}

func TestSmallAndHealthySendersAreLeftAlone(t *testing.T) {
	client := tests.New(t)
	small := sender(client)
	week(client, &small, 100, 50, 0)
	healthy := sender(client)
	week(client, &healthy, 1000, 10, 0)

	check(sending.PauseUnhealthy(client.Context()))

	for _, workspace := range []models.Workspace{small, healthy} {
		if status := workspaceNow(client, workspace).SendingStatus; status != models.Active {
			t.Errorf("%s = %s", workspace.Name, status)
		}
	}
}

func TestOwnersSeeThePauseAndResumeSending(t *testing.T) {
	client := tests.New(t)
	owner, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	week(client, &workspace, 1000, 78, 0)
	check(sending.PauseUnhealthy(client.Context()))
	developer := tests.MemberOf(client, &workspace, models.Developer)
	pause := "/w/" + workspace.Slug + "/sending-pause"

	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/overview").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Has("paused").Etc() }).
		AssertProp("can_resume", true)
	client.ActingAs(&developer).Delete(pause).AssertForbidden()
	client.ActingAs(&owner).Delete(pause).AssertRedirect("/w/" + workspace.Slug + "/overview")

	workspace = workspaceNow(client, workspace)
	if workspace.SendingStatus != models.Active || workspace.StatusNote != nil {
		t.Errorf("workspace = %s %v", workspace.SendingStatus, workspace.StatusNote)
	}
}
