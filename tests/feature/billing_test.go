package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"
	"go.laravel.com/webtest"

	"app/billing"
	"app/models"
	"app/notifications"
	"app/tests"
)

const creemSecret = "whsec_test"

func billed(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"BILLING":              "creem",
		"CREEM_API_KEY":        "creem_test_key",
		"CREEM_WEBHOOK_SECRET": creemSecret,
		"CREEM_PRODUCTS": "send_monthly=prod_send,send_yearly=prod_send_y,send_inbox_monthly=prod_inbox," +
			"send_marketing_monthly=prod_marketing,engage_monthly=prod_engage,engage_yearly=prod_engage_y",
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
		"id":        workspace.ID.String() + "-" + id,
		"eventType": kind,
		"object": map[string]any{
			"id":                        "sub_" + workspace.ID.String(),
			"status":                    status,
			"product":                   map[string]any{"id": "prod_send"},
			"customer":                  map[string]any{"id": "cus_" + workspace.ID.String()},
			"current_period_start_date": "2026-12-01T00:00:00Z",
			"current_period_end_date":   "2099-01-01T00:00:00Z",
			"metadata":                  map[string]any{"workspace_id": workspace.ID.String()},
		},
	}
}

// afterTrial is a member's workspace whose trial is over, so only a subscription lets it send.
func afterTrial(client *laraveltest.Client, role models.Role) (models.User, models.Workspace) {
	user, workspace := tests.Member(client, role)
	check(model.Update(client.Context(), &workspace, db.Values{"trial_ends_at": client.Now().Add(-time.Hour)}))

	return user, workspace
}

func subscribed(client *laraveltest.Client, workspace *models.Workspace, plan models.Plan) {
	customer, subscription, now := "cus_"+workspace.ID.String(), "sub_"+workspace.ID.String(), client.Now()
	check(model.Create(client.Context(), &models.BillingSubscription{
		WorkspaceID:         workspace.ID,
		Plan:                plan,
		Interval:            models.Monthly,
		Status:              models.SubscriptionActive,
		CreemSubscriptionID: &subscription,
		CreemCustomerID:     &customer,
		ProductID:           "prod_send",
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
	return must(billing.GateOf(client.Context(), workspace)).CanSend()
}

func TestBillingOffShowsNothingAndNeverBlocks(t *testing.T) {
	client := tests.New(t)
	owner, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&owner)

	if !canSend(client, &workspace) {
		t.Error("billing off blocked sending")
	}
	as.Get("/w/"+workspace.Slug+"/settings").AssertOK().AssertProp("billing", nil)
	as.Get("/w/"+workspace.Slug+"/overview").AssertOK().AssertProp("billing", nil)
	client.PostBody("/webhooks/creem", "application/json", []byte("{}")).AssertNotFound()
	as.PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "send", "interval": "monthly"}).AssertNotFound()
}

func TestWebhooksNeedCreemsSignature(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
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
	_, workspace := afterTrial(client, models.Owner)
	if canSend(client, &workspace) {
		t.Fatal("a workspace without a subscription can send")
	}

	subscription := subscriptionEvent("evt_0", "subscription.active", &workspace, "active")["object"]
	deliver(client, map[string]any{
		"id":        workspace.ID.String() + "-evt_1",
		"eventType": "checkout.completed",
		"object": map[string]any{
			"id": "ch_1", "subscription": subscription, "metadata": map[string]any{"workspace_id": workspace.ID.String()},
		},
	}).AssertOK()

	row := must(models.SubscriptionOf(client.Context(), workspace.ID))
	if row.Status != models.SubscriptionActive || row.Plan != models.PlanSend || row.Interval != models.Monthly || *row.CreemCustomerID != "cus_"+workspace.ID.String() {
		t.Errorf("subscription = %s %s %s %v", row.Status, row.Plan, row.Interval, row.CreemCustomerID)
	}
	if !canSend(client, &workspace) {
		t.Error("an active subscription can't send")
	}
}

func TestSubscriptionEventsMoveTheWorkspaceBetweenStates(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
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
		"id": workspace.ID.String() + "-evt_dispute", "eventType": "dispute.created",
		"object": map[string]any{"subscription": map[string]any{"id": "sub_" + workspace.ID.String()}},
	}).AssertOK()
	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionDisputed {
		t.Errorf("status = %s", status)
	}
}

func TestALatePaymentKeepsEverythingWorking(t *testing.T) {
	client := billed(t)
	owner, workspace := afterTrial(client, models.Owner)
	deliver(client, subscriptionEvent("evt_1", "subscription.active", &workspace, "active"))

	deliver(client, subscriptionEvent("evt_2", "subscription.update", &workspace, "past_due")).AssertOK()
	if !canSend(client, &workspace) {
		t.Error("a late payment stops sending at once")
	}
	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/overview").
		AssertOK().
		AssertProp("billing.can_send", true).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("billing.subscription.past_due_since", func(since string) bool { return since != "" }).Etc()
		})

	deliver(client, subscriptionEvent("evt_3", "subscription.update", &workspace, "unpaid")).AssertOK()
	client.Travel(30 * 24 * time.Hour)
	if !canSend(client, &workspace) {
		t.Error("an unpaid subscription stopped sending before Creem canceled it")
	}

	deliver(client, subscriptionEvent("evt_4", "subscription.expired", &workspace, "expired")).AssertOK()
	if canSend(client, &workspace) {
		t.Error("an expired subscription still sends")
	}
}

func TestARedeliveredEventChangesNothing(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
	deliver(client, subscriptionEvent("evt_1", "subscription.active", &workspace, "active"))
	deliver(client, subscriptionEvent("evt_2", "subscription.paused", &workspace, "paused"))

	deliver(client, subscriptionEvent("evt_1", "subscription.active", &workspace, "active")).AssertOK()

	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionPaused {
		t.Errorf("status = %s", status)
	}
}

func TestAnEventThatArrivesLateDoesNotUndoANewerOne(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
	canceled := subscriptionEvent("evt_late_2", "subscription.canceled", &workspace, "canceled")
	canceled["created_at"] = client.Now().UnixMilli()
	active := subscriptionEvent("evt_late_1", "subscription.active", &workspace, "active")
	active["created_at"] = client.Now().Add(-time.Minute).UnixMilli()

	deliver(client, canceled).AssertOK()
	deliver(client, active).AssertOK()

	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionCanceled {
		t.Errorf("status = %s", status)
	}
}

func TestAnAPISendWithoutASubscriptionIsRefused(t *testing.T) {
	client := billed(t)
	s := sendingWorkspace(client)
	client.Travel(8 * 24 * time.Hour)

	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).
		AssertStatus(402).
		AssertJSONPath("error.code", "billing_required")
}

func TestOwnersCheckOutThePlanTheyPick(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client).
		Respond("api.creem.io/v1/checkouts", httpclienttest.JSON(map[string]string{"checkout_url": "https://checkout.creem.io/ch_1"})).
		Respond("api.creem.io/v1/customers/billing", httpclienttest.JSON(map[string]string{"customer_portal_link": "https://creem.io/portal/cus_1"}))
	owner, workspace := afterTrial(client, models.Owner)
	as := client.ActingAs(&owner)

	as.Get("/w/"+workspace.Slug+"/settings").
		AssertOK().
		AssertProp("billing.subscribed", false).
		AssertProp("billing.can_send", false)
	as.PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "engage", "interval": "yearly"}).
		AssertRedirect("https://checkout.creem.io/ch_1")
	creem.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		metadata, _ := data["metadata"].(map[string]any)
		return req.HasHeader("x-api-key", "creem_test_key") &&
			data["product_id"] == "prod_engage_y" &&
			strings.HasSuffix(data["success_url"].(string), "/w/"+workspace.Slug+"/overview?checkout=done") &&
			metadata["workspace_id"] == workspace.ID.String() &&
			data["trial_period_days"] == nil
	})

	subscribed(client, &workspace, models.PlanSend)
	as.Post("/w/"+workspace.Slug+"/billing-portals", nil).AssertRedirect("https://creem.io/portal/cus_1")
}

func TestACheckoutDuringTheTrialIsFirstChargedWhenTheTrialEnds(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client).
		Respond("api.creem.io/v1/checkouts", httpclienttest.JSON(map[string]string{"checkout_url": "https://checkout.creem.io/ch_1"}))
	owner, workspace := tests.Member(client, models.Owner)
	check(model.Update(client.Context(), &workspace, db.Values{"trial_ends_at": client.Now().Add(36 * time.Hour)}))

	client.ActingAs(&owner).PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "send", "interval": "monthly"}).
		AssertRedirect("https://checkout.creem.io/ch_1")
	creem.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["trial_period_days"] == float64(2)
	})
}

func TestAddingAnAddOnChargesNowAndRemovingOneWaits(t *testing.T) {
	client := billed(t)
	owner, workspace := afterTrial(client, models.Owner)
	creem := httpclienttest.New(client).
		Respond("api.creem.io/v1/subscriptions/sub_"+workspace.ID.String()+"/upgrade", httpclienttest.JSON(map[string]string{"id": "sub_" + workspace.ID.String()}))
	subscribed(client, &workspace, models.PlanSend)
	as := client.ActingAs(&owner).WithoutRedirects()
	upgraded := func(product, behavior string) func(*httpclienttest.Request) bool {
		return func(req *httpclienttest.Request) bool {
			return req.Data()["product_id"] == product && req.Data()["update_behavior"] == behavior
		}
	}

	as.PutJSON("/w/"+workspace.Slug+"/subscription", map[string]string{"plan": "send_inbox", "interval": "monthly"}).
		AssertStatus(http.StatusFound)
	creem.AssertSent(upgraded("prod_inbox", "proration-charge-immediately"))
	if row := must(models.SubscriptionOf(client.Context(), workspace.ID)); row.Plan != models.PlanSendInbox || row.ProductID != "prod_inbox" {
		t.Errorf("subscription = %s %s", row.Plan, row.ProductID)
	}

	as.PutJSON("/w/"+workspace.Slug+"/subscription", map[string]string{"plan": "send", "interval": "monthly"}).
		AssertStatus(http.StatusFound)
	creem.AssertSent(upgraded("prod_send", "proration-none"))
	if row := must(models.SubscriptionOf(client.Context(), workspace.ID)); row.Plan != models.PlanSend {
		t.Errorf("plan = %s", row.Plan)
	}
}

func TestAPlanChangeNeedsASubscription(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client)
	owner, workspace := afterTrial(client, models.Owner)

	client.ActingAs(&owner).
		PutJSON("/w/"+workspace.Slug+"/subscription", map[string]string{"plan": "engage", "interval": "monthly"}).
		AssertInvalid("plan")
	creem.AssertNothingSent()
}

func TestWebhooksRecordThePlanOfTheProduct(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
	event := subscriptionEvent("evt_1", "subscription.active", &workspace, "active")
	event["object"].(map[string]any)["product"] = map[string]any{"id": "prod_marketing"}

	deliver(client, event).AssertOK()

	if row := must(models.SubscriptionOf(client.Context(), workspace.ID)); row.Plan != models.PlanSendMarketing || row.Interval != models.Monthly {
		t.Errorf("subscription = %s %s", row.Plan, row.Interval)
	}
}

func TestANewWorkspaceSendsThroughItsSevenDayTrial(t *testing.T) {
	client := billed(t)
	owner, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&owner)

	if !canSend(client, &workspace) {
		t.Error("a new workspace can't send")
	}
	as.Get("/w/"+workspace.Slug+"/overview").
		AssertProp("billing.trial.days_left", 7).
		AssertProp("billing.trial.ended", false).
		AssertProp("can_manage_billing", true)

	client.Travel(5 * 24 * time.Hour)
	as.Get("/w/"+workspace.Slug+"/overview").AssertProp("billing.trial.days_left", 2)

	client.Travel(49 * time.Hour)
	if canSend(client, &workspace) {
		t.Error("the workspace still sends after its trial")
	}
	as.Get("/w/"+workspace.Slug+"/overview").
		AssertProp("billing.trial.ended", true).
		AssertProp("billing.can_send", false)
}

func TestSendsAreRefusedOnceTheTrialEnds(t *testing.T) {
	client := billed(t)
	s := sendingWorkspace(client)

	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertStatus(202)

	client.Travel(8 * 24 * time.Hour)
	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).
		AssertStatus(402).
		AssertJSONPath("error.code", "billing_required")
}

func TestSubscribingEndsTheTrialBox(t *testing.T) {
	client := billed(t)
	owner, workspace := tests.Member(client, models.Owner)
	subscribed(client, &workspace, models.PlanEngage)

	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/overview").
		AssertProp("billing.subscribed", true).
		AssertProp("billing.trial", nil)
}

func TestMembersOnlySeeTheTrial(t *testing.T) {
	client := billed(t)
	member, workspace := tests.Member(client, models.Member)
	owner := tests.MemberOf(client, &workspace, models.Owner)

	client.ActingAs(&member).Get("/w/"+workspace.Slug+"/overview").
		AssertProp("can_manage_billing", false).
		AssertProp("billing.trial.ended", false).
		AssertProp("billing.owner", owner.Name)
}

func TestOwnersHearTwoDaysBeforeTheTrialEndsOnce(t *testing.T) {
	client := billed(t)
	sent := notificationtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	member := tests.MemberOf(client, &workspace, models.Member)
	_, paying := tests.Member(client, models.Owner)
	subscribed(client, &paying, models.PlanSend)

	check(billing.RemindTrials(client.Context()))
	sent.AssertNothingSent()

	client.Travel(121 * time.Hour)
	check(billing.RemindTrials(client.Context()))
	check(billing.RemindTrials(client.Context()))

	sent.AssertSentTimes[notifications.TrialEnding](1)
	sent.AssertSentTo(&owner, func(trial notificationtest.Sent[notifications.TrialEnding]) bool {
		return trial.Notification.Workspace == workspace.Name &&
			trial.Notification.EndsOn == workspace.TrialEndsAt.Format("Jan 2")
	})
	sent.AssertNotSentTo[notifications.TrialEnding](&member)
}

func TestOnlyOwnersSeeBilling(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
	member := tests.MemberOf(client, &workspace, models.Member)
	as := client.ActingAs(&member)

	as.Get("/w/"+workspace.Slug+"/settings").AssertOK().AssertProp("billing", nil)
	as.PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "send", "interval": "monthly"}).AssertForbidden()

	secondOwner := tests.MemberOf(client, &workspace, models.Owner)
	client.ActingAs(&secondOwner).Get("/w/"+workspace.Slug+"/overview").AssertProp("can_manage_billing", true)
}

func abandonedCheckout(status string) func(client *laraveltest.Client) *httpclienttest.Fake {
	return func(client *laraveltest.Client) *httpclienttest.Fake {
		return httpclienttest.New(client).
			Respond("api.creem.io/v1/checkouts?checkout_id=ch_1", httpclienttest.JSON(map[string]string{"id": "ch_1", "status": status})).
			Respond("api.creem.io/v1/checkouts", httpclienttest.JSON(map[string]string{"id": "ch_1", "checkout_url": "https://checkout.creem.io/ch_1"}))
	}
}

func checkoutLookups(creem *httpclienttest.Fake) int {
	lookups := 0
	for _, req := range creem.Sent() {
		if req.Method == http.MethodGet {
			lookups++
		}
	}

	return lookups
}

func TestAnAbandonedCheckoutIsPointedOutUntilDismissed(t *testing.T) {
	client := billed(t)
	creem := abandonedCheckout("pending")(client)
	owner, workspace := afterTrial(client, models.Owner)
	as := client.ActingAs(&owner)

	as.Get("/w/"+workspace.Slug+"/overview").AssertProp("billing.unfinished_checkout", false)
	as.PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "send", "interval": "monthly"}).
		AssertRedirect("https://checkout.creem.io/ch_1")

	as.Get("/w/"+workspace.Slug+"/overview").AssertProp("billing.unfinished_checkout", true)
	as.Get("/w/"+workspace.Slug+"/settings").AssertProp("billing.unfinished_checkout", true)
	if lookups := checkoutLookups(creem); lookups != 1 {
		t.Errorf("Creem was asked %d times, want once while the answer is cached", lookups)
	}

	as.WithoutRedirects().Delete("/w/" + workspace.Slug + "/unfinished-checkout").AssertStatus(http.StatusFound)
	client.Travel(time.Hour)
	as.Get("/w/"+workspace.Slug+"/overview").AssertProp("billing.unfinished_checkout", false)
	if lookups := checkoutLookups(creem); lookups != 1 {
		t.Errorf("Creem was asked %d times after the note was dismissed", lookups)
	}
}

func TestAFinishedCheckoutIsNotPointedOut(t *testing.T) {
	client := billed(t)
	creem := abandonedCheckout("completed")(client)
	owner, workspace := afterTrial(client, models.Owner)
	as := client.ActingAs(&owner)
	as.PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "send", "interval": "monthly"})

	as.Get("/w/"+workspace.Slug+"/overview").AssertProp("billing.unfinished_checkout", false)

	subscribed(client, &workspace, models.PlanSend)
	client.Travel(time.Hour)
	as.Get("/w/"+workspace.Slug+"/overview").AssertProp("billing.unfinished_checkout", false)
	if lookups := checkoutLookups(creem); lookups != 1 {
		t.Errorf("Creem was asked %d times, want no more once the subscription arrived", lookups)
	}
}

func TestPlanChangesWaitForALatePayment(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client)
	owner, workspace := afterTrial(client, models.Owner)
	subscribed(client, &workspace, models.PlanSend)
	must(model.Query[models.BillingSubscription]().WhereEq("workspace_id", workspace.ID).
		Update(client.Context(), db.Values{"status": models.SubscriptionPastDue}))

	client.ActingAs(&owner).
		PutJSON("/w/"+workspace.Slug+"/subscription", map[string]string{"plan": "send_inbox", "interval": "monthly"}).
		AssertInvalid("plan")
	creem.AssertNothingSent()
}

func TestOwnersWithASubscriptionCannotStartAnotherCheckout(t *testing.T) {
	client := billed(t)
	creem := httpclienttest.New(client)
	owner, workspace := afterTrial(client, models.Owner)
	subscribed(client, &workspace, models.PlanSend)

	client.ActingAs(&owner).
		PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "engage", "interval": "monthly"}).
		AssertInvalid("plan")
	creem.AssertNothingSent()
}

func TestCheckoutCompletedWithMissingOrMalformedWorkspaceIDDoesNotFail(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)

	for i, badID := range []string{"", "not-a-uuid"} {
		deliver(client, map[string]any{
			"id":        workspace.ID.String() + "-evt_bad_" + string(rune('a'+i)),
			"eventType": "checkout.completed",
			"object": map[string]any{
				"id":       "ch_bad",
				"metadata": map[string]any{"workspace_id": badID},
			},
		}).AssertOK()
	}
}

func TestConcurrentAndOutOfOrderWebhooksPreserveNewestState(t *testing.T) {
	client := billed(t)
	_, workspace := afterTrial(client, models.Owner)
	check(model.Update(client.Context(), &workspace, db.Values{
		"pending_checkout_id": "ch_pending",
		"pending_checkout_at": client.Now(),
	}))

	active := subscriptionEvent("evt_concurrent_active", "subscription.active", &workspace, "active")
	active["created_at"] = client.Now().UnixMilli()
	checkout := map[string]any{
		"id":         workspace.ID.String() + "-evt_concurrent_checkout",
		"eventType":  "checkout.completed",
		"created_at": client.Now().UnixMilli(),
		"object": map[string]any{
			"id":           "ch_pending",
			"subscription": active["object"],
			"metadata":     map[string]any{"workspace_id": workspace.ID.String()},
		},
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, payload := range []map[string]any{checkout, active} {
		wg.Go(func() {
			errs <- billing.Handle(db.Concurrent(client.Context()), must(json.Marshal(payload)))
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		check(err)
	}

	updatedWorkspace := must(model.Find[models.Workspace](client.Context(), workspace.ID))
	if updatedWorkspace.PendingCheckoutID != nil {
		t.Errorf("pending_checkout_id = %v, want cleared", *updatedWorkspace.PendingCheckoutID)
	}
	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionActive {
		t.Fatalf("status = %s, want active", status)
	}

	// Out-of-order concurrent subscription updates keep the newest state.
	newer := subscriptionEvent("evt_ooo_newer", "subscription.canceled", &workspace, "canceled")
	newer["created_at"] = client.Now().Add(time.Minute).UnixMilli()
	older := subscriptionEvent("evt_ooo_older", "subscription.paused", &workspace, "paused")
	older["created_at"] = client.Now().Add(30 * time.Second).UnixMilli()

	errs = make(chan error, 2)
	for _, payload := range []map[string]any{newer, older} {
		wg.Go(func() {
			errs <- billing.Handle(db.Concurrent(client.Context()), must(json.Marshal(payload)))
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		check(err)
	}
	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionCanceled {
		t.Fatalf("status = %s, want canceled", status)
	}

	// A dispute updates last_event_at so a delayed older subscription.* event cannot overwrite disputed back to active.
	dispute := map[string]any{
		"id":         workspace.ID.String() + "-evt_dispute_late",
		"eventType":  "dispute.created",
		"created_at": client.Now().Add(2 * time.Minute).UnixMilli(),
		"object":     map[string]any{"subscription": map[string]any{"id": "sub_" + workspace.ID.String()}},
	}
	deliver(client, dispute).AssertOK()

	delayedActive := subscriptionEvent("evt_delayed_active", "subscription.active", &workspace, "active")
	delayedActive["created_at"] = client.Now().Add(90 * time.Second).UnixMilli()
	deliver(client, delayedActive).AssertOK()

	if status := subscriptionStatus(client, &workspace); status != models.SubscriptionDisputed {
		t.Errorf("status = %s, want disputed", status)
	}
}

func TestTrialsRunOnWhilePlansAreComingSoon(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BILLING":              "creem",
		"CREEM_API_KEY":        "creem_test_key",
		"CREEM_WEBHOOK_SECRET": creemSecret,
		"CREEM_PRODUCTS":       "send_monthly=prod_send",
		"PLANS_COMING_SOON":    "true",
	}))
	creem := httpclienttest.New(client)
	sent := notificationtest.New(client)
	owner, workspace := afterTrial(client, models.Owner)
	tests.Member(client, models.Owner)
	as := client.ActingAs(&owner)

	as.Get("/w/"+workspace.Slug+"/settings").
		AssertOK().
		AssertProp("billing.plans_soon", true).
		AssertProp("billing.can_send", true).
		AssertProp("billing.trial.ended", false).
		AssertProp("billing.trial.extended", true)
	gate := must(billing.GateOf(client.Context(), &workspace))
	if !gate.CanSend() || !gate.Has(models.Marketing) || !gate.Has(models.Mailboxes) {
		t.Fatalf("an extended trial should keep everything open, got %+v", gate.Locked())
	}

	as.PostJSON("/w/"+workspace.Slug+"/checkouts", map[string]string{"plan": "send", "interval": "monthly"}).
		AssertInvalid("plan")
	creem.AssertNothingSent()

	client.Travel(121 * time.Hour)
	check(billing.RemindTrials(client.Context()))
	sent.AssertNothingSent()
}
