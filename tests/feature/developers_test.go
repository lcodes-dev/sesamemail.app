package feature_test

import (
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
	"app/webhooks"
)

func TestKeysDirectSendingAndWebhooksShareOnePage(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	httpclienttest.New(client).Respond("hooks.acme.io/*", httpclienttest.Status(502))
	user, workspace, _ := sendingMember(client, models.Developer)
	_, _, err := models.IssueApiKey(client.Context(), &workspace, "Production app", &user)
	check(err)
	target := endpoint(client, &workspace, "https://hooks.acme.io/events", "delivery")
	delivery := must(webhooks.Queue(client.Context(), &workspace, &target, "delivery", nil, map[string]any{}))
	client.Attempt(webhooks.DeliverWebhook{DeliveryID: delivery.ID}).AssertFailed()

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/developers").
		AssertInertia("developers/Show").
		AssertProp("keys.0.name", "Production app").
		AssertProp("regions.0.smtp_host", "email-smtp.eu-west-1.amazonaws.com").
		AssertProp("regions.0.configuration_set", "sesame-"+workspace.Slug).
		AssertProp("webhooks.0.waiting", 1).
		AssertProp("webhooks.0.last_code", 502).
		AssertProp("workspace.failing_webhooks", 1).
		AssertProp("can_manage", true)
}

func TestTenantWorkspacesHaveNoDirectSending(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.TenantMember(client, models.Developer)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/developers").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 0).Etc() })
}

func TestTheOldPagesRedirect(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	base := "/w/" + workspace.Slug
	as := client.ActingAs(&user)

	as.Get(base + "/api-keys").AssertRedirect(base + "/developers")
	as.Get(base + "/direct-sending").AssertRedirect(base + "/developers")
	as.Get(base + "/regions").AssertRedirect(base + "/settings/aws")
}
