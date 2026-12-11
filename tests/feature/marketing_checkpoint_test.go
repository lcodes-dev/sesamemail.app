package feature_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/audience"
	"app/aws"
	"app/jobs"
	"app/models"
	"app/tests"
)

func launchCampaign(t *testing.T, client *laraveltest.Client, owner *models.User, workspace *models.Workspace, name string) models.Campaign {
	t.Helper()
	ctx := client.Context()
	list := must(model.Related[models.ContactList](workspace, "contact_lists").First(ctx))
	template := must(model.Related[models.Template](workspace, "templates").First(ctx))
	client.ActingAs(owner).PostJSON(campaignsPath(workspace), map[string]any{
		"name":                name,
		"list_id":             list.ID,
		"from_address":        "news@acme.io",
		"template_version_id": template.ApprovedVersionID,
	}).AssertRedirectContains(campaignsPath(workspace) + "/")
	campaign := must(model.Query[models.Campaign]().WhereEq("name", name).First(ctx))
	client.ActingAs(owner).PostJSON(campaignPath(workspace, &campaign)+"/launches", nil).AssertRedirectContains(campaignPath(workspace, &campaign))

	return must(model.Find[models.Campaign](ctx, campaign.ID))
}

// Phase 5's checkpoint: a campaign to a confirmed list completes, and unsubscribes and bounces are reflected.
func TestACampaignToAConfirmedListCompletesAndItsFalloutIsReflected(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client, queuetest.Except(jobs.SendMessage{}))
	ctx := client.Context()
	owner, workspace := tests.Member(client, models.Owner)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	_, key := must2(models.IssueApiKey(ctx, &workspace, "Signup form", &owner))
	people := []string{"ana@example.com", "bo+bounce@example.com", "cy+complaint@example.com", "fay@example.com"}

	client.ActingAs(&owner).PostJSON("/w/"+workspace.Slug+"/contact-lists", map[string]any{"name": "News", "double_opt_in": true, "from_address": "news@acme.io"}).
		AssertRedirectContains("/contact-lists")
	list := must(model.Related[models.ContactList](&workspace, "contact_lists").First(ctx))
	for _, email := range people {
		client.WithToken(key).PostJSON("/v1/lists/"+list.ID.String()+"/contacts", map[string]any{"email": email}).AssertJSONPath("status", "pending")
		contact := must(model.Related[models.Contact](&workspace, "contacts").WhereEq("email", email).First(ctx))
		client.Post(must(audience.ConfirmationURL(ctx, &contact, &list)), nil).AssertStatus(302)
		if status := must(audience.MemberStatusOf(ctx, &list, contact.ID)); status != models.MemberSubscribed {
			t.Errorf("%s = %s", email, status)
		}
	}

	client.ActingAs(&owner).PostJSON(templatesPath(&workspace), map[string]any{"name": "December news", "kind": "marketing"}).
		AssertRedirectContains(templatesPath(&workspace) + "/")
	template := must(model.Related[models.Template](&workspace, "templates").First(ctx))
	client.ActingAs(&owner).PostJSON(templatePath(&workspace, &template)+"/approvals", map[string]any{"version_id": template.DraftVersionID}).
		AssertRedirectContains(templatePath(&workspace, &template))

	campaign := launchCampaign(t, client, &owner, &workspace, "December")
	if campaign.Status != models.CampaignSending || campaign.Total != 4 {
		t.Fatalf("campaign = %s %d", campaign.Status, campaign.Total)
	}
	check(audience.Feed(ctx))
	check(client.Tick("ses.ingest"))

	if campaign = reloadCampaign(client, &campaign); campaign.Status != models.CampaignCompleted || campaign.Sent != 4 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Sent)
	}
	events := must(model.Query[models.EmailEvent]().WhereEq("campaign_id", campaign.ID).Get(ctx))
	if len(events) != 8 || slices.ContainsFunc(events, func(e models.EmailEvent) bool { return e.CampaignRecipientID == nil }) {
		t.Errorf("events = %d", len(events))
	}
	if counts := client.ActingAs(&owner).Get(campaignPath(&workspace, &campaign)).Prop[[]any]("events"); len(counts) != 4 {
		t.Errorf("event counts = %v", counts)
	}
	for email, want := range map[string]models.ContactStatus{"bo+bounce@example.com": models.ContactBounced, "cy+complaint@example.com": models.ContactComplained} {
		if got := must(model.Related[models.Contact](&workspace, "contacts").WhereEq("email", email).First(ctx)).Status; got != want {
			t.Errorf("%s = %s", email, got)
		}
	}
	client.AssertDatabaseCount("suppressions", 2)

	sent := tests.FakeAWS(client).Sent()
	toAna := sent[slices.IndexFunc(sent, func(e aws.OutgoingEmail) bool { return e.To[0] == "ana@example.com" })]
	client.Post(strings.Trim(toAna.Headers[0][1], "<>"), url.Values{"List-Unsubscribe": {"One-Click"}}).AssertOK()

	again := launchCampaign(t, client, &owner, &workspace, "January")
	if again.Total != 1 {
		t.Errorf("total = %d", again.Total)
	}
	check(audience.Feed(ctx))
	if sent := tests.FakeAWS(client).Sent(); sent[len(sent)-1].To[0] != "fay@example.com" {
		t.Errorf("last = %v", sent[len(sent)-1].To)
	}
	if sending := client.ActingAs(&owner).Get("/w/" + workspace.Slug).Prop[[]any]("sending"); len(sending) != 0 {
		t.Errorf("sending = %v", sending)
	}
}
