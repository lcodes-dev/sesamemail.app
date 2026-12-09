package feature_test

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
	"app/webhooks"
)

func endpoint(client *laraveltest.Client, workspace *models.Workspace, url string, eventTypes ...string) models.Webhook {
	webhook := models.Webhook{WorkspaceID: workspace.ID, URL: url, EventTypes: db.JSON[[]string]{V: eventTypes}, Enabled: true}
	check(model.Create(client.Context(), &webhook))

	return webhook
}

func firstDelivery(client *laraveltest.Client) models.WebhookDelivery {
	return must(model.Query[models.WebhookDelivery]().First(client.Context()))
}

func TestSubscribedEndpointsGetSignedEvents(t *testing.T) {
	client := tests.New(t)
	hooks := httpclienttest.New(client).Respond("hooks.acme.io/*", httpclienttest.Status(200))
	s := sendingWorkspace(client)
	endpoint(client, &s.workspace, "https://hooks.acme.io/deliveries", "delivery")
	endpoint(client, &s.workspace, "https://hooks.acme.io/bounces", "bounce")
	send := email("a@example.com")
	send["client_ref"] = "order-42"

	client.WithToken(s.key).PostJSON("/v1/send", send).AssertAccepted()
	check(client.Tick("ses.ingest"))

	hooks.AssertSentCount(1)
	hooks.AssertSent(func(req *httpclienttest.Request) bool {
		data, _ := req.Data()["data"].(map[string]any)
		signature := req.Header.Get(webhooks.SignatureHeader)
		return req.URL == "https://hooks.acme.io/deliveries" && req.Data()["type"] == "delivery" &&
			data["client_ref"] == "order-42" && strings.HasPrefix(signature, "t=") && strings.Contains(signature, ",v1=")
	})
	if status := firstDelivery(client).Status; status != models.DeliveryDelivered {
		t.Errorf("status = %s", status)
	}
}

func TestAFailedDeliveryIsRetriedByTheJob(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	httpclienttest.New(client).Respond("hooks.acme.io/*", httpclienttest.Status(502))
	user, workspace := tests.Member(client, models.Owner)
	target := endpoint(client, &workspace, "https://hooks.acme.io/events", "delivery")
	delivery := must(webhooks.Queue(client.Context(), &workspace, &target, "delivery", nil, map[string]any{}))

	client.Attempt(webhooks.DeliverWebhook{DeliveryID: delivery.ID}).AssertFailed()

	delivery = must(model.Find[models.WebhookDelivery](client.Context(), delivery.ID))
	if delivery.Attempts != 1 || delivery.ResponseCode == nil || *delivery.ResponseCode != 502 {
		t.Errorf("delivery = %d %v", delivery.Attempts, delivery.ResponseCode)
	}
	client.ActingAs(&user).Get("/w/"+workspace.Slug).AssertProp("failing_webhooks.0.waiting", 1)
	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/webhooks").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("endpoints.0.waiting", 1).Equals("endpoints.0.last_code", 502).Has("endpoints.0.waiting_since")
	})
}

func TestAfterARotationBothSecretsSignForADay(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	original := must(models.SecretOf(ctx, workspace.ID))
	first := original.Signing(ctx)

	client.ActingAs(&user).Post("/w/"+workspace.Slug+"/webhook-secret-rotations", nil).AssertRedirect("/w/" + workspace.Slug + "/webhooks")

	secret := must(models.SecretOf(ctx, workspace.ID))
	rotated := secret.Signing(ctx)
	if len(rotated) != 2 || rotated[1] != first[0] {
		t.Fatalf("rotated = %v, first = %v", rotated, first)
	}
	if signature := webhooks.Signature(rotated, 1, []byte("{}")); strings.Count(signature, "v1=") != 2 {
		t.Errorf("signature = %s", signature)
	}
	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/webhooks").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("secret", rotated[0]).Has("rotated_at")
	})
	manager := tests.MemberOf(client, &workspace, models.CampaignManager)
	client.ActingAs(&manager).Get("/w/"+workspace.Slug+"/webhooks").AssertProp("secret", nil)

	client.Travel(25 * time.Hour)
	if signing := secret.Signing(client.Context()); len(signing) != 1 {
		t.Errorf("signing = %v", signing)
	}
}

func TestEndpointsNeedHTTPSAndAMemberWhoMayManageSending(t *testing.T) {
	client := tests.New(t)
	owner, workspace := tests.Member(client, models.Owner)
	viewer := tests.MemberOf(client, &workspace, models.CampaignManager)
	webhooksPath := "/w/" + workspace.Slug + "/webhooks"
	body := func(url string) map[string]any {
		return map[string]any{"url": url, "event_types": []string{"delivery"}}
	}

	client.ActingAs(&viewer).PostJSON(webhooksPath, body("https://hooks.acme.io")).AssertForbidden()
	as := client.ActingAs(&owner)
	as.PostJSON(webhooksPath, body("http://hooks.acme.io")).AssertUnprocessable()
	as.PostJSON(webhooksPath, body("https://hooks.acme.io")).AssertRedirect(webhooksPath)

	client.AssertDatabaseCount("webhook_endpoints", 1)
}

func TestOtherWorkspacesEndpointsAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	_, other := tests.Member(client, models.Owner)
	theirs := endpoint(client, &other, "https://hooks.other.io", "delivery")

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/webhooks/" + theirs.ID.String()).AssertNotFound()
}

func TestPrivateAndInternalAddressesAreRefused(t *testing.T) {
	for _, private := range []string{"127.0.0.1", "10.0.0.8", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fd00::1", "::ffff:10.0.0.1"} {
		if webhooks.IsPublic(netip.MustParseAddr(private)) {
			t.Errorf("%s is public", private)
		}
	}
	if !webhooks.IsPublic(netip.MustParseAddr("93.184.216.34")) {
		t.Error("93.184.216.34 isn't public")
	}
}

func TestSendOutcomesReachWebhooksToo(t *testing.T) {
	client := tests.New(t)
	hooks := httpclienttest.New(client).Respond("hooks.acme.io/*", httpclienttest.Status(200))
	s := sendingWorkspace(client)
	endpoint(client, &s.workspace, "https://hooks.acme.io/sends", "message.accepted", "message.rejected")

	for _, to := range []string{"a@example.com", "b+reject@example.com"} {
		client.WithToken(s.key).PostJSON("/v1/send", email(to)).AssertAccepted()
	}

	hooks.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["type"] == "message.accepted" })
	hooks.AssertSent(func(req *httpclienttest.Request) bool {
		data, _ := req.Data()["data"].(map[string]any)
		return req.Data()["type"] == "message.rejected" && data["state_reason"] == "ses_rejected:MessageRejected"
	})
}

func TestAnAPISendEndsAsADeliveredWebhook(t *testing.T) {
	client := tests.New(t)
	hooks := httpclienttest.New(client).Respond("hooks.acme.io/*", httpclienttest.Status(200))
	s := sendingWorkspace(client)
	endpoint(client, &s.workspace, "https://hooks.acme.io/sesame", "delivery")

	id := client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted().JSON[map[string]any]()["id"]
	check(client.Tick("ses.ingest"))

	message := firstMessage(client, &s.workspace)
	if message.ID.String() != id || *messageNow(client, message).LastEvent != "delivery" {
		t.Errorf("message %s (%v), want %v", message.ID, message.LastEvent, id)
	}
	if status := firstDelivery(client).Status; status != models.DeliveryDelivered {
		t.Errorf("status = %s", status)
	}
	hooks.AssertSentCount(1)
}

func TestOldDeliveriesArePruned(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	target := endpoint(client, &workspace, "https://hooks.acme.io/events", "delivery")
	must(webhooks.Queue(client.Context(), &workspace, &target, "delivery", nil, map[string]any{}))

	client.Travel(8 * 24 * time.Hour)
	check(webhooks.Prune(client.Context()))

	client.AssertDatabaseEmpty("webhook_deliveries")
}
