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

func TestOwnersInviteTeammatesAndChangeTheirRoles(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&owner)
	team := "/w/" + workspace.Slug + "/memberships"

	as.PostJSON(team, map[string]any{"email": "Luca@Acme.io", "role": "member"}).AssertRedirect("/w/" + workspace.Slug + "/settings")
	if len(emails.Queued[mails.Invitation]()) != 1 {
		t.Error("want one invitation queued")
	}
	invited := must(model.Query[models.Membership]().WhereEq("status", models.MembershipInvited).First(client.Context()))
	if invited.Role != models.Member {
		t.Errorf("role = %s", invited.Role)
	}

	as.PatchJSON(team+"/"+invited.ID.String(), map[string]any{"role": "owner"}).AssertRedirect("/w/" + workspace.Slug + "/settings")
	if role := must(model.Find[models.Membership](client.Context(), invited.ID)).Role; role != models.Owner {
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

func TestSelfHostedInvitesAlsoShowTheLinkToShare(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)

	link := client.ActingAs(&owner).
		PostJSON("/w/"+workspace.Slug+"/memberships", map[string]any{"email": "luca@acme.io", "role": "member"}).
		Flash[string]("invite_url")
	if sent := emails.Queued[mails.Invitation](); len(sent) != 1 || link != sent[0].Mailable.URL {
		t.Errorf("invite_url = %q", link)
	}
}

func TestSaasInvitesOnlyGoByEmail(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))
	mailtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)

	client.ActingAs(&owner).
		PostJSON("/w/"+workspace.Slug+"/memberships", map[string]any{"email": "luca@acme.io", "role": "member"}).
		AssertFlashMissing("invite_url")
}

func TestOwnersCanInvitePromoteDemoteAndKeepTheLastOwner(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	ownerMembership := membershipOf(client, owner)
	secondOwner := tests.MemberOf(client, &workspace, models.Owner)
	secondMembership := membershipOf(client, secondOwner)
	as := client.ActingAs(&owner)
	team := "/w/" + workspace.Slug + "/memberships"

	as.PostJSON(team, map[string]any{"email": "boss@acme.io", "role": "admin"}).AssertInvalid("role")

	// With two active owners, one owner can demote or remove the other.
	as.PatchJSON(team+"/"+secondMembership.ID.String(), map[string]any{"role": "member"}).AssertRedirect("/w/" + workspace.Slug + "/settings")
	if role := must(model.Find[models.Membership](client.Context(), secondMembership.ID)).Role; role != models.Member {
		t.Errorf("role = %s, want member", role)
	}

	// Now only one active owner remains, so they cannot demote or remove themselves.
	as.PatchJSON(team+"/"+ownerMembership.ID.String(), map[string]any{"role": "member"}).AssertInvalid("role")
	as.Delete(team + "/" + ownerMembership.ID.String()).AssertForbidden()

	// Promote second user back to owner, then remove them.
	as.PatchJSON(team+"/"+secondMembership.ID.String(), map[string]any{"role": "owner"}).AssertRedirect("/w/" + workspace.Slug + "/settings")
	as.Delete(team + "/" + secondMembership.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/settings")
	client.AssertDatabaseCount("memberships", 1)
}

func TestMembersSeeTheTeamButCannotChangeIt(t *testing.T) {
	client := tests.New(t)
	member, workspace := tests.Member(client, models.Member)
	other := membershipOf(client, tests.MemberOf(client, &workspace, models.Member))
	as := client.ActingAs(&member)

	page := as.Get("/w/"+workspace.Slug+"/settings").
		AssertProp("can_manage_team", false).
		AssertProp("can_manage_aws", false)
	if len(page.Prop[[]any]("team")) != 2 {
		t.Error("want two people on the team")
	}
	as.PostJSON("/w/"+workspace.Slug+"/memberships", map[string]any{"email": "luca@acme.io", "role": "member"}).AssertForbidden()
	as.Delete("/w/" + workspace.Slug + "/memberships/" + other.ID.String()).AssertForbidden()
}

func TestOwnersEnableAnotherRegion(t *testing.T) {
	client := multiRegion(t)
	started := workflowtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "us-east-1")
	as := client.ActingAs(&owner)
	regions := "/w/" + workspace.Slug + "/connection-regions"

	if avail := as.Get("/w/" + workspace.Slug + "/settings/aws").Prop[[]string]("available"); slices.Contains(avail, "us-east-1") || !slices.Contains(avail, "eu-west-1") {
		t.Errorf("settings/aws available = %v", avail)
	}
	as.WithoutRedirects().PostJSON(regions, map[string]any{"region": "eu-west-1"}).AssertStatus(http.StatusFound)

	started.AssertStarted(func(w workflows.EnableRegion) bool { return w.Region == "eu-west-1" })
}

func TestMembersCannotEnableRegions(t *testing.T) {
	client := multiRegion(t)
	member, workspace := tests.Member(client, models.Member)
	tests.SendingRegion(client, &workspace, "us-east-1")

	client.ActingAs(&member).PostJSON("/w/"+workspace.Slug+"/connection-regions", map[string]any{"region": "eu-west-1"}).AssertForbidden()
}
