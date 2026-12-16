package feature_test

import (
	"testing"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestMembersSeeTheirWorkspaceAndRole(t *testing.T) {
	client := tests.New(t)
	membership := client.Create(factories.Membership.State(factories.WithRole(models.Member)))
	workspace := membership.Workspace

	client.ActingAs(membership.User).Get("/w/"+workspace.Slug+"/overview").
		AssertOK().
		AssertProp("workspace.slug", workspace.Slug).
		AssertProp("workspace.role", "member").
		AssertProp("workspaces.0.slug", workspace.Slug)
}

func TestOtherPeopleCannotFindTheWorkspace(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace)
	stranger := client.Create(factories.User)

	client.ActingAs(&stranger).Get("/w/" + workspace.Slug + "/overview").AssertNotFound()
}

func TestInvitedPeopleAreNotMembersYet(t *testing.T) {
	client := tests.New(t)
	membership := client.Create(factories.Membership.State(factories.Invited))
	client.ActingAs(membership.User).Get("/w/" + membership.Workspace.Slug + "/overview").AssertNotFound()
}
