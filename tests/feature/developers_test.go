package feature_test

import (
	"testing"

	"app/models"
	"app/tests"
)

func TestKeysAndDirectSendingShareOnePage(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.Developer)
	_, _, err := models.IssueApiKey(client.Context(), &workspace, "Production app", &user)
	check(err)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/developers").
		AssertInertia("developers/Show").
		AssertProp("keys.0.name", "Production app").
		AssertProp("regions.0.smtp_host", "email-smtp.eu-west-1.amazonaws.com").
		AssertProp("regions.0.configuration_set", "sesame-"+workspace.Slug).
		AssertProp("can_manage", true)
}

func TestTheOldPagesRedirect(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	base := "/w/" + workspace.Slug
	as := client.ActingAs(&user)

	as.Get(base + "/api-keys").AssertRedirect(base + "/developers")
	as.Get(base + "/direct-sending").AssertRedirect(base + "/developers")
	as.Get(base + "/regions").AssertRedirect(base + "/settings")
}
