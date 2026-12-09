package feature_test

import (
	"net/http"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/mails"
	"app/models"
	"app/tests"
	"app/workflows"
)

func membershipOf(client *laraveltest.Client, user models.User) models.Membership {
	return must(model.Query[models.Membership]().WhereEq("user_id", user.ID).First(client.Context()))
}

func TestAdminsInviteTeammatesAndChangeTheirRoles(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	admin, workspace := tests.Member(client, models.Admin)
	as := client.ActingAs(&admin)
	team := "/w/" + workspace.Slug + "/memberships"

	as.PostJSON(team, map[string]any{"email": "Luca@Acme.io", "role": "developer"}).AssertRedirect("/w/" + workspace.Slug + "/settings")
	if len(emails.Queued[mails.Invitation]()) != 1 {
		t.Error("want one invitation queued")
	}
	invited := must(model.Query[models.Membership]().WhereEq("status", models.MembershipInvited).First(client.Context()))
	if invited.Role != models.Developer {
		t.Errorf("role = %s", invited.Role)
	}

	as.PatchJSON(team+"/"+invited.ID.String(), map[string]any{"role": "campaign_manager"}).AssertRedirect("/w/" + workspace.Slug + "/settings")
	if role := must(model.Find[models.Membership](client.Context(), invited.ID)).Role; role != models.CampaignManager {
		t.Errorf("role = %s", role)
	}

	page := as.Get("/w/"+workspace.Slug+"/settings").
		AssertInertia("settings/Show").
		AssertProp("team.1.email", "luca@acme.io").
		AssertProp("team.1.status", "invited").
		AssertProp("can_manage_team", true)
	if len(page.Prop[[]any]("team")) != 2 {
		t.Error("want two people on the team")
	}

	as.Delete(team + "/" + invited.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/settings")
	client.AssertDatabaseCount("memberships", 1)
}

func TestNobodyIsInvitedAsOwnerAndTheOwnerStays(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	admin, workspace := tests.Member(client, models.Admin)
	owner := membershipOf(client, tests.MemberOf(client, &workspace, models.Owner))
	as := client.ActingAs(&admin)
	team := "/w/" + workspace.Slug + "/memberships"

	as.PostJSON(team, map[string]any{"email": "boss@acme.io", "role": "owner"}).AssertInvalid("role")
	as.PatchJSON(team+"/"+owner.ID.String(), map[string]any{"role": "developer"}).AssertInvalid("role")
	as.Delete(team + "/" + owner.ID.String()).AssertForbidden()
}

func TestDevelopersSeeTheTeamButCannotChangeIt(t *testing.T) {
	client := tests.New(t)
	developer, workspace := tests.Member(client, models.Developer)
	manager := membershipOf(client, tests.MemberOf(client, &workspace, models.CampaignManager))
	as := client.ActingAs(&developer)

	page := as.Get("/w/"+workspace.Slug+"/settings").
		AssertProp("can_manage_team", false).
		AssertProp("can_manage_aws", false)
	if len(page.Prop[[]any]("team")) != 2 {
		t.Error("want two people on the team")
	}
	as.PostJSON("/w/"+workspace.Slug+"/memberships", map[string]any{"email": "luca@acme.io", "role": "developer"}).AssertForbidden()
	as.Delete("/w/" + workspace.Slug + "/memberships/" + manager.ID.String()).AssertForbidden()
}

func TestOwnersEnableAnotherRegion(t *testing.T) {
	client := multiRegion(t)
	started := workflowtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "us-east-1")
	as := client.ActingAs(&owner)
	regions := "/w/" + workspace.Slug + "/connection-regions"

	as.Get("/w/"+workspace.Slug+"/settings").AssertProp("available", []any{"eu-west-1"})
	as.PostJSON(regions, map[string]any{"region": "us-east-1"}).AssertInvalid("region")
	as.Get("/w/"+workspace.Slug+"/settings/aws").AssertProp("available", []any{"eu-west-1"})
	as.WithoutRedirects().PostJSON(regions, map[string]any{"region": "eu-west-1"}).AssertStatus(http.StatusFound)

	started.AssertStarted(func(w workflows.ConnectAws) bool {
		return !w.Discover && slices.Equal(w.Regions, []string{"us-east-1", "eu-west-1"})
	})
}

func TestDevelopersCannotEnableRegions(t *testing.T) {
	client := multiRegion(t)
	developer, workspace := tests.Member(client, models.Developer)
	tests.SendingRegion(client, &workspace, "us-east-1")

	client.ActingAs(&developer).PostJSON("/w/"+workspace.Slug+"/connection-regions", map[string]any{"region": "eu-west-1"}).AssertForbidden()
}
