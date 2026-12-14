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

func TestInboxesStopReceivingWithoutTheInboxAddOn(t *testing.T) {
	client := planned(t)
	_, workspace := onPlan(client, models.PlanSend)
	receivingInbox(client, &workspace)

	if !tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", "")) {
		t.Fatal("SES didn't receive the email")
	}
	check(client.Tick("ses.inbound"))

	if got := conversations(client); len(got) != 0 {
		t.Errorf("conversations = %d, want none", len(got))
	}
	if drops(client, "inbound_not_in_plan") != 1 {
		t.Error("the email wasn't counted as dropped for the plan")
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
