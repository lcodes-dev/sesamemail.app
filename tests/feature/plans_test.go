package feature_test

import (
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func planned(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"BILLING":        "creem",
		"CREEM_API_KEY":  "creem_test_key",
		"CREEM_PRODUCTS": "send_monthly=prod_send,engage_monthly=prod_engage",
	}))
}

// onPlan is an owner's workspace past its trial, on the plan given.
func onPlan(client *laraveltest.Client, plan models.Plan) (models.User, models.Workspace) {
	owner, workspace := afterTrial(client, models.Owner)
	creemID, periodEnd := "sub_"+workspace.ID.String(), client.Now().Add(10*24*time.Hour)
	check(model.Create(client.Context(), &models.BillingSubscription{
		WorkspaceID:         workspace.ID,
		Plan:                plan,
		Interval:            models.Monthly,
		Status:              models.SubscriptionActive,
		CreemSubscriptionID: &creemID,
		ProductID:           "prod_send",
		CurrentPeriodEnd:    &periodEnd,
	}))

	return owner, workspace
}

func TestSendAloneLocksListsAndCampaignsButNotTemplates(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanSend)
	as := client.ActingAs(&owner)

	for _, page := range []string{"/campaigns", "/contact-lists"} {
		as.Get("/w/"+workspace.Slug+page).
			AssertOK().
			AssertInertia("PlanRequired").
			AssertProp("feature", "marketing").
			AssertProp("workspace.locked", []any{"marketing", "mailboxes"})
	}
	as.PostJSON("/w/"+workspace.Slug+"/contact-lists", map[string]string{"name": "News"}).
		AssertInertia("PlanRequired")
	as.Get("/w/" + workspace.Slug + "/templates").AssertInertia("templates/Index")
}

func TestMarketingPlansAndTheTrialOpenCampaigns(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanSendMarketing)
	trialing, trialWorkspace := tests.Member(client, models.Owner)

	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/campaigns").
		AssertInertia("campaigns/Index").
		AssertProp("workspace.locked", []any{"mailboxes"})
	client.ActingAs(&trialing).Get("/w/"+trialWorkspace.Slug+"/campaigns").
		AssertInertia("campaigns/Index").
		AssertProp("workspace.locked", []any{})
}

func TestADowngradeKeepsMarketingUntilThePeriodEnds(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanEngage)
	httpclienttest.New(client).
		Respond("api.creem.io/v1/subscriptions/sub_"+workspace.ID.String()+"/upgrade", httpclienttest.JSON(map[string]string{"id": "sub_1"}))
	as := client.ActingAs(&owner).WithoutRedirects()

	as.PutJSON("/w/"+workspace.Slug+"/subscription", map[string]string{"plan": "send", "interval": "monthly"}).
		AssertStatus(http.StatusFound)

	row := must(models.SubscriptionOf(client.Context(), workspace.ID))
	if row.Plan != models.PlanSend || row.PreviousPlan == nil || *row.PreviousPlan != models.PlanEngage {
		t.Errorf("plan = %s, previous = %v", row.Plan, row.PreviousPlan)
	}
	as.Get("/w/" + workspace.Slug + "/campaigns").AssertInertia("campaigns/Index")

	client.Travel(11 * 24 * time.Hour)
	as.Get("/w/"+workspace.Slug+"/campaigns").
		AssertInertia("PlanRequired").
		AssertProp("billing.subscription.plan", "send")
}

func TestInboxesNeedTheInboxAddOn(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanSend)
	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/inboxes").
		AssertInertia("PlanRequired").
		AssertProp("feature", "mailboxes")

	owner, workspace = onPlan(client, models.PlanSendInbox)
	client.ActingAs(&owner).Get("/w/" + workspace.Slug + "/inboxes").AssertInertia("inboxes/Index")
}

func TestRemovingInboxLeavesItsInboxesReadOnly(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanSend)
	inbox := models.Inbox{WorkspaceID: workspace.ID, IdentityID: tests.VerifiedDomain(client, &workspace, "acme.io").ID, Name: "Support", LocalPart: "support", Kind: models.SupportInbox}
	check(model.Create(client.Context(), &inbox))
	as := client.ActingAs(&owner)

	as.Get("/w/"+workspace.Slug+"/inboxes").
		AssertInertia("inboxes/Index").
		AssertProp("workspace.locked", []any{"marketing", "mailboxes"})
	as.PostJSON("/w/"+workspace.Slug+"/saved-replies", map[string]string{"title": "Thanks", "body": "Thanks!"}).
		AssertInertia("PlanRequired").
		AssertProp("feature", "mailboxes")
}

func TestMailIsHeldWithoutTheInboxAddOnAndFiledOnceInboxIsBack(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanSend)
	inbox := receivingInbox(client, &workspace)
	check(model.Update(client.Context(), &inbox, db.Values{"auto_reply": true, "auto_reply_text": "Thanks."}))
	fake := tests.FakeAWS(client)

	if !fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", "")) {
		t.Fatal("SES didn't receive the email")
	}
	check(client.Tick("ses.inbound"))

	if got := conversations(client); len(got) != 0 {
		t.Errorf("conversations = %d, want the email out of sight", len(got))
	}
	if sent := fake.Sent(); len(sent) != 0 {
		t.Errorf("sent = %+v, want no automatic reply while Inbox is off", sent)
	}
	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/inboxes").
		AssertInertia("inboxes/Index").
		AssertProp("held_emails", 1)

	client.Travel(time.Hour)
	must(model.Query[models.BillingSubscription]().WhereEq("workspace_id", workspace.ID).
		Update(client.Context(), db.Values{"plan": models.PlanSendInbox}))
	check(client.Tick("ses.inbound"))

	got := conversations(client)
	if len(got) != 1 || got[0].Subject != "Help" || got[0].LastMessageAt.After(client.Now().Add(-30*time.Minute)) {
		t.Fatalf("conversations = %+v, want the held email filed as it arrived", got)
	}
	if sent := fake.Sent(); len(sent) != 0 {
		t.Errorf("sent = %+v, want no late automatic reply", sent)
	}
	if held := must(model.Query[models.HeldEmail]().Count(client.Context())); held != 0 {
		t.Errorf("held = %d, want none left", held)
	}
}

func TestALatePaymentKeepsInboxesReceivingAndReplying(t *testing.T) {
	client := planned(t)
	owner, workspace := onPlan(client, models.PlanEngage)
	longAgo := client.Now().Add(-30 * 24 * time.Hour)
	must(model.Query[models.BillingSubscription]().WhereEq("workspace_id", workspace.ID).
		Update(client.Context(), db.Values{"status": models.SubscriptionUnpaid, "past_due_since": longAgo}))
	receivingInbox(client, &workspace)

	if !tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", "")) {
		t.Fatal("SES didn't receive the email")
	}
	check(client.Tick("ses.inbound"))

	if got := conversations(client); len(got) != 1 {
		t.Errorf("conversations = %d, want the email filed", len(got))
	}
	client.ActingAs(&owner).PostJSON("/w/"+workspace.Slug+"/saved-replies", map[string]string{"name": "Thanks", "body": "Thanks!"})
	if count := must(model.Query[models.SavedReply]().Count(client.Context())); count != 1 {
		t.Error("an overdue payment stopped the team writing replies")
	}
}
