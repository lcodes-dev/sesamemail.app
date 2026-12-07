package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"uuid"

	"app/billing"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const creemSecret = "whsec_test"

func billed(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"BILLING":               "creem",
		"CREEM_API_KEY":         "creem_test_key",
		"CREEM_WEBHOOK_SECRET":  creemSecret,
		"CREEM_PRODUCT_OWN_AWS": "prod_own",
		"CREEM_PRODUCT_MANAGED": "prod_managed",
	}))
}

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(creemSecret))
	mac.Write(body)

	return hex.EncodeToString(mac.Sum(nil))
}

func deliver(client *laraveltest.Client, event map[string]any) *webtest.Response {
	body := must(json.Marshal(event))

	return client.WithHeader("creem-signature", sign(body)).PostBody("/webhooks/creem", "application/json", body)
}

func subscriptionEvent(id, kind string, workspace *models.Workspace, status string) map[string]any {
	return map[string]any{
		"id":        id,
		"eventType": kind,
		"object": map[string]any{
			"id":                        "sub_1",
			"status":                    status,
			"product":                   map[string]any{"id": "prod_own"},
			"customer":                  map[string]any{"id": "cus_1"},
			"current_period_start_date": "2026-12-01T00:00:00Z",
			"current_period_end_date":   "2099-01-01T00:00:00Z",
			"metadata":                  map[string]any{"workspace_id": workspace.ID.String()},
		},
	}
}

func subscribed(client *laraveltest.Client, workspace *models.Workspace) {
	customer, subscription, now := "cus_1", "sub_1", client.Now()
	check(model.Create(client.Context(), &models.BillingSubscription{
		WorkspaceID:         workspace.ID,
		Plan:                models.PlanManaged,
		Status:              models.SubscriptionActive,
		CreemSubscriptionID: &subscription,
		CreemCustomerID:     &customer,
		ProductID:           "prod_managed",
		CurrentPeriodStart:  &now,
	}))
}

func subscriptionStatus(client *laraveltest.Client, workspace *models.Workspace) models.SubscriptionStatus {
	subscription := must(models.SubscriptionOf(client.Context(), workspace.ID))
	if subscription == nil {
		return ""
	}

	return subscription.Status
}

func canSend(client *laraveltest.Client, workspace *models.Workspace) bool {
	return must(billing.CanSend(client.Context(), workspace))
}

func TestBillingOffShowsNothingAndNeverBlocks(t *testing.T) {
	client := tests.New(t)
	owner, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&owner)

	if denial := must(billing.Admit(client.Context(), &workspace, uuid.NewV7(), 10)); denial != "" {
		t.Errorf("denial = %q", denial)
	}
	as.Get("/w/"+workspace.Slug+"/settings").AssertOK().AssertProp("billing", nil)
	as.Get("/w/"+workspace.Slug).AssertOK().AssertProp("billing", nil)
	client.PostBody("/webhooks/creem", "application/json", []byte("{}")).AssertNotFound()
	as.Post("/w/"+workspace.Slug+"/checkouts", nil).AssertNotFound()
}

func TestWebhooksNeedCreemsSignature(t *testing.T) {
	client := billed(t)
	_, workspace := tests.Member(client, models.Owner)
	body := must(json.Marshal(subscriptionEvent("evt_1", "subscription.active", &workspace, "active")))

	client.WithHeader("creem-signature", sign([]byte(strings.ReplaceAll(string(body), "active", "paused")))).
		PostBody("/webhooks/creem", "application/json", body).
		AssertUnauthorized()

	if status := subscriptionStatus(client, &workspace); status != "" {
		t.Errorf("status = %s", status)
	}
}

func TestACompletedCheckoutLetsTheWorkspaceSend(t *testing.T) {
	client := billed(t)
	_, workspace := tests.Member(client, models.Owner)
	if canSend(client, &workspace) {
		t.Fatal("a workspace without a subscription can send")
	}

	subscription := subscriptionEvent("evt_0", "subscription.active", &workspace, "active")["object"]
	deliver(client, map[string]any{
		"id":        "evt_1",
		"eventType": "checkout.completed",
		"object": map[string]any{
			"id": "ch_1", "subscription": subscription, "metadata": map[string]any{"workspace_id": workspace.ID.String()},
		},
	}).AssertOK()

	row := must(models.SubscriptionOf(client.Context(), workspace.ID))
	if row.Status != models.SubscriptionActive || row.Plan != models.PlanOwnAWS || *row.CreemCustomerID != "cus_1" {
		t.Errorf("subscription = %s %s %v", row.Status, row.Plan, row.CreemCustomerID)
	}
	if !canSend(client, &workspace) {
		t.Error("an active subscription can't send")
	}
}

func TestSubscriptionEventsMoveTheWorkspaceBetweenStates(t *testing.T) {
	client := billed(t)
	_, workspace := tests.Member(client, models.Owner)
	steps := []struct {
		kind, status string
		want         models.SubscriptionStatus
		sends        bool
	}{
		{"subscription.paid", "active", models.SubscriptionActive, true},
		{"subscription.paused", "paused", models.SubscriptionPaused, false},
		{"subscription.update", "active", models.SubscriptionActive, true},
		{"subscription.canceled", "canceled", models.SubscriptionCanceled, true},
		{"subscription.expired", "expired", models.SubscriptionExpired, false},
	}

	for i, step := range steps {
		deliver(client, subscriptionEvent("evt_"+string(rune('a'+i)), step.kind, &workspace, step.status)).AssertOK()

		if status, sends := subscriptionStatus(client, &workspace), canSend(client, &workspace); status != step.want || sends != step.sends {
			t.Errorf("after %s: status = %s, can send = %v", step.kind, status, sends)
		}
	}

	deliver(client, map[string]any{
		"id": "evt_dispute", "eventType": "dispute.created",
		"object": map[string]any{"subscription": map[string]any{"id": "sub_1"}},
	}).AssertOK()
	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionDisputed {
		t.Errorf("status = %s", status)
	}
}

func TestAFailedPaymentLeavesAWeekOfGrace(t *testing.T) {
	client := billed(t)
	owner, workspace := tests.Member(client, models.Owner)
	deliver(client, subscriptionEvent("evt_1", "subscription.active", &workspace, "active"))

	deliver(client, subscriptionEvent("evt_2", "subscription.update", &workspace, "past_due")).AssertOK()
	if !canSend(client, &workspace) {
		t.Error("a late payment stops sending at once")
	}
	client.ActingAs(&owner).Get("/w/"+workspace.Slug).
		AssertOK().
		AssertProp("billing.can_send", true).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("billing.subscription.past_due_since", func(since string) bool { return since != "" }).Etc()
		})

	deliver(client, subscriptionEvent("evt_3", "subscription.update", &workspace, "unpaid")).AssertOK()
	client.Travel(8 * 24 * time.Hour)
	if canSend(client, &workspace) {
		t.Error("an unpaid subscription still sends after the grace period")
	}
}

func TestARedeliveredEventChangesNothing(t *testing.T) {
	client := billed(t)
	_, workspace := tests.Member(client, models.Owner)
	deliver(client, subscriptionEvent("evt_1", "subscription.active", &workspace, "active"))
	deliver(client, subscriptionEvent("evt_2", "subscription.paused", &workspace, "paused"))

	deliver(client, subscriptionEvent("evt_1", "subscription.active", &workspace, "active")).AssertOK()

	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionPaused {
		t.Errorf("status = %s", status)
	}
}

func TestAnAPISendWithoutASubscriptionIsRefused(t *testing.T) {
	client := billed(t)
	s := sending(client)

	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).
		AssertStatus(402).
		AssertJSONPath("error.code", "billing_required")
}

func TestManagedSendsAreCountedOnceAndTestSendsNotAtAll(t *testing.T) {
	client := billed(t)
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	subscribed(client, &workspace)
	ctx, reference := client.Context(), uuid.NewV7()

	if denial := must(billing.Admit(ctx, &workspace, reference, 3)); denial != "" {
		t.Errorf("denial = %q", denial)
	}
	must(billing.Admit(ctx, &workspace, reference, 3))
	must(billing.Admit(ctx, &workspace, uuid.NewV7(), 0))

	records := must(model.Query[models.UsageRecord]().Get(ctx))
	if len(records) != 1 || records[0].Emails != 3 {
		t.Errorf("records = %+v", records)
	}

	check(billing.Release(ctx, reference))
	client.AssertDatabaseEmpty("usage_records")
}

func TestUsageIsReportedUnderOneIDAcrossRetries(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client).Respond("api.creem.io/*", httpclienttest.NewSequence(
		httpclienttest.Status(500), httpclienttest.Status(202),
	))
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	subscribed(client, &workspace)
	ctx := client.Context()
	must(billing.Admit(ctx, &workspace, uuid.NewV7(), 2))
	must(billing.Admit(ctx, &workspace, uuid.NewV7(), 5))

	if err := billing.ReportUsage(ctx); err == nil {
		t.Fatal("a failed report succeeded")
	}
	check(billing.ReportUsage(ctx))
	check(billing.ReportUsage(ctx))

	type report struct {
		Events []struct {
			EventID    string         `json:"event_id"`
			CustomerID string         `json:"customer_id"`
			Properties map[string]int `json:"properties"`
		} `json:"events"`
	}
	sent := creem.Sent()
	if len(sent) != 2 {
		t.Fatalf("sent %d reports", len(sent))
	}
	first, second := must(sent[0].JSON[report]()), must(sent[1].JSON[report]())
	if first.Events[0].EventID != second.Events[0].EventID {
		t.Errorf("event ids = %s, %s", first.Events[0].EventID, second.Events[0].EventID)
	}
	if event := second.Events[0]; event.CustomerID != "cus_1" || event.Properties["emails"] != 7 {
		t.Errorf("event = %+v", event)
	}
	client.AssertDatabaseMissing("usage_records", map[string]any{"reported_at": nil})
}

func TestOwnersCheckOutAndManageBillingOnCreem(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client).
		Respond("api.creem.io/v1/checkouts", httpclienttest.JSON(map[string]string{"checkout_url": "https://checkout.creem.io/ch_1"})).
		Respond("api.creem.io/v1/customers/billing", httpclienttest.JSON(map[string]string{"customer_portal_link": "https://creem.io/portal/cus_1"}))
	owner, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&owner)

	as.Get("/w/"+workspace.Slug+"/settings").
		AssertOK().
		AssertProp("billing.plan", "own_aws").
		AssertProp("billing.can_send", false)
	as.Post("/w/"+workspace.Slug+"/checkouts", nil).AssertRedirect("https://checkout.creem.io/ch_1")
	creem.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		metadata, _ := data["metadata"].(map[string]any)
		return req.HasHeader("x-api-key", "creem_test_key") &&
			data["product_id"] == "prod_own" &&
			metadata["workspace_id"] == workspace.ID.String()
	})

	subscribed(client, &workspace)
	as.Post("/w/"+workspace.Slug+"/billing-portals", nil).AssertRedirect("https://creem.io/portal/cus_1")
}

func TestOnlyTheOwnerSeesBilling(t *testing.T) {
	client := billed(t)
	_, workspace := tests.Member(client, models.Owner)
	admin := tests.MemberOf(client, &workspace, models.Admin)
	as := client.ActingAs(&admin)

	as.Get("/w/"+workspace.Slug+"/settings").AssertOK().AssertProp("billing", nil)
	as.Post("/w/"+workspace.Slug+"/checkouts", nil).AssertForbidden()
}
