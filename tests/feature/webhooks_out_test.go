package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/events"
	"app/models"
	"app/ses/ingest"
	"app/tests"
	"app/webhooks"
)

const hook = "https://hooks.example.com/sesame"

func endpointOf(client *laraveltest.Client, workspace *models.Workspace, kinds ...events.Type) models.WebhookEndpoint {
	return must(webhooks.Add(client.Context(), workspace.ID, nil, webhooks.Endpoint{URL: hook, EventTypes: kinds}))
}

func deliveries(client *laraveltest.Client) []models.WebhookDelivery {
	return must(model.Query[models.WebhookDelivery]().OrderBy("created_at").OrderBy("id").Get(client.Context()))
}

func happened(client *laraveltest.Client, workspace *models.Workspace, kind events.Type) {
	check(webhooks.Queue(client.Context(), events.Activity{
		WorkspaceID: workspace.ID, Type: kind, OccurredAt: date.Now(client.Context()), Data: map[string]any{"recipient": "jane@example.com"},
	}))
}

func TestSignaturesMatchTheStandardWebhooksReference(t *testing.T) {
	signature := must(webhooks.Sign([]string{"whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"}, "msg_p5jXN8AQM9LWM0D4loKWxJek",
		time.Unix(1614265330, 0), []byte(`{"test": 2432232314}`)))
	if signature != "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=" {
		t.Errorf("signature = %s", signature)
	}
}

func TestABounceReachesTheEndpointsThatListenForIt(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)
	requests := httpclienttest.New(client).Respond(hook, httpclienttest.Text("ok"))
	endpointOf(client, &s.workspace)
	endpointOf(client, &s.workspace, events.EmailOpened)

	check(ingest.Ingest(client.Context(), &region, notification(topic, bounce(*s.region.ConfigSet))))

	requests.AssertSentCount(1)
	requests.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.HasPrefix(req.Header.Get("webhook-signature"), "v1,") && req.Data()["type"] == "email.bounced"
	})
	if sent := deliveries(client); len(sent) != 1 || sent[0].Status != models.DeliverySent || *sent[0].StatusCode != http.StatusOK {
		t.Errorf("deliveries = %+v", sent)
	}
}

func TestAFailedDeliveryIsTriedAgainUntilItsGivenUp(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	httpclienttest.New(client).Respond(hook, httpclienttest.Status(500))
	endpointOf(client, &workspace)
	happened(client, &workspace, events.EmailBounced)

	first := deliveries(client)[0]
	if wait := first.NextAttemptAt.Sub(date.Now(client.Context())); first.Status != models.DeliveryPending || first.Attempts != 1 || wait > 6*time.Second {
		t.Fatalf("after one failure: %s, %d attempts, next in %s", first.Status, first.Attempts, wait)
	}
	for range 7 {
		check(model.Update(client.Context(), &first, db.Values{"next_attempt_at": date.Now(client.Context()).Add(-time.Second)}))
		check(webhooks.Deliver{DeliveryID: first.ID}.Handle(client.Context()))
		first = deliveries(client)[0]
	}
	if first.Status != models.DeliveryFailed || first.Attempts != 8 {
		t.Errorf("in the end: %s after %d attempts", first.Status, first.Attempts)
	}
}

func TestAnEndpointIsTurnedOffWhenItsGoneOrFailsForDays(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		failing time.Duration
		off     bool
	}{
		"gone":             {410, 0, true},
		"failing for days": {500, 6 * 24 * time.Hour, true},
		"failing today":    {500, time.Hour, false},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			_, workspace := tests.Member(client, models.Owner)
			httpclienttest.New(client).Respond(hook, httpclienttest.Status(test.status))
			endpoint := endpointOf(client, &workspace)
			check(model.Update(client.Context(), &endpoint, db.Values{"failing_since": date.Now(client.Context()).Add(-test.failing)}))

			happened(client, &workspace, events.EmailBounced)

			if now := must(model.Find[models.WebhookEndpoint](client.Context(), endpoint.ID)); now.Enabled == test.off {
				t.Errorf("enabled = %v", now.Enabled)
			}
		})
	}
}

func TestRotatingTheSecretSignsWithBothForADay(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	requests := httpclienttest.New(client).Respond(hook, httpclienttest.Text("ok"))
	endpoint := endpointOf(client, &workspace)
	page := "/w/" + workspace.Slug + "/webhooks/" + endpoint.ID.String()

	client.ActingAs(&user).WithHeader("Referer", page).Post(page+"/secrets", nil).AssertRedirect(page)
	happened(client, &workspace, events.EmailBounced)

	requests.AssertSent(func(req *httpclienttest.Request) bool {
		return len(strings.Fields(req.Header.Get("webhook-signature"))) == 2
	})
}

func TestMembersManageEndpointsOnTheDevelopersPage(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	httpclienttest.New(client).Respond(hook, httpclienttest.Text("ok"))
	as := client.ActingAs(&user)
	base := "/w/" + workspace.Slug + "/webhooks"

	as.PostJSON(base, map[string]any{"url": "http://hooks.example.com"}).AssertInvalid("url")
	as.PostJSON(base, map[string]any{"url": hook})
	endpoint := must(model.Query[models.WebhookEndpoint]().First(client.Context()))
	page := base + "/" + endpoint.ID.String()
	as.WithHeader("Referer", page).PostJSON(page+"/deliveries", map[string]any{}).AssertRedirect(page)
	as.Get(page).AssertInertia("developers/Webhook").AssertProp("deliveries.data.0.status", "delivered")
	as.PutJSON(page, map[string]any{"url": hook, "enabled": false}).AssertRedirect(page)
	happened(client, &workspace, events.EmailBounced)
	if sent := deliveries(client); len(sent) != 1 {
		t.Errorf("an endpoint that's off got %d deliveries", len(sent))
	}
	as.Delete(page).AssertRedirect("/w/" + workspace.Slug + "/developers")
}

func TestAKeyOnlyDoesWhatItsAccessCovers(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	key := func(scopes ...models.Scope) string {
		_, plaintext, err := models.IssueApiKey(client.Context(), &workspace, "App", scopes, nil, &user)
		check(err)
		return plaintext
	}
	email := map[string]any{"from": "hello@acme.io", "to": []string{"jane@example.com"}, "subject": "Hi", "text": "Hi"}

	client.WithToken(key(models.ScopeSend)).PostJSON("/v1/send", email).AssertAccepted()
	client.WithToken(key(models.ScopeSend)).GetJSON("/v1/webhooks").AssertForbidden().AssertJSONPath("error.code", "scope")
	client.WithToken(key(models.ScopeWebhooks)).PostJSON("/v1/send", email).AssertForbidden()
	client.WithToken(key(models.ScopeAll)).PostJSON("/v1/webhooks", map[string]any{"url": hook}).AssertCreated().
		AssertJSONPathWhere("secret", func(secret string) bool { return strings.HasPrefix(secret, "whsec_") })
	client.WithToken(key(models.ScopeWebhooks)).GetJSON("/v1/webhooks").AssertOK().
		AssertJSONPath("data.0.url", hook).AssertJSONMissingPath("data.0.secret")
}
