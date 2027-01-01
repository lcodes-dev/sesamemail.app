package feature_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/audience"
	"app/campaigns"
	"app/jobs"
	"app/models"
	"app/tests"
)

type campaignSetup struct {
	owner     models.User
	workspace models.Workspace
	sender    models.Identity
	list      models.ContactList
	version   models.TemplateVersion
	queued    *queuetest.Fake
}

func join(client *laraveltest.Client, list *models.ContactList, email string) models.Contact {
	contact, _ := must2(audience.Subscribe(client.Context(), list, audience.NewMember{Email: email}, audience.Consent{Kind: models.ConsentAPI, Attested: true}))

	return contact
}

func must2[A, B any](a A, b B, err error) (A, B) {
	check(err)

	return a, b
}

// setupCampaign builds a list where only ana and fay can receive: bo hasn't confirmed, cy left, dee bounced and
// eve is suppressed.
func setupCampaign(client *laraveltest.Client) campaignSetup {
	ctx := client.Context()
	owner, workspace := tests.Member(client, models.Owner)
	sender := tests.VerifiedDomain(client, &workspace, "acme.io")
	from := "news@acme.io"
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News", DoubleOptIn: true, FromAddress: &from}
	check(model.Create(ctx, &list))
	queued := queuetest.New(client, queuetest.Except(jobs.SendMessage{}))
	must2(audience.Subscribe(ctx, &list, audience.NewMember{Email: "bo@example.com"}, audience.Consent{Kind: models.ConsentAPI}))
	for _, email := range []string{"ana@example.com", "fay@example.com", "eve@example.com"} {
		join(client, &list, email)
	}
	dee := join(client, &list, "dee@example.com")
	check(model.Update(ctx, &dee, db.Values{"status": models.ContactBounced}))
	cy := join(client, &list, "cy@example.com")
	check(audience.Unsubscribe(ctx, &list, &cy, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true}))
	check(models.Suppress(ctx, workspace.ID, "eve@example.com", models.Manual, "test", models.Origin{}))

	template := models.Template{WorkspaceID: workspace.ID, Name: "Spring", Slug: "spring", Kind: models.TemplateMarketing}
	check(model.Create(ctx, &template))
	version := must(actions.SaveVersion(ctx, &template, actions.Draft{
		Subject: "Spring is here",
		HTML:    `<p>Hi {{ first_name }}</p><a href="{{ unsubscribe_url }}">Leave</a>`,
	}, actions.Author{}))
	check(actions.Approve(ctx, &template, &version, &owner))

	return campaignSetup{owner: owner, workspace: workspace, sender: sender, list: list, version: version, queued: queued}
}

func (s *campaignSetup) wizard() map[string]any {
	return map[string]any{
		"name":                "Spring sale",
		"list_id":             s.list.ID,
		"from_address":        "News@Acme.io",
		"template_version_id": s.version.ID,
	}
}

func (s *campaignSetup) draft(client *laraveltest.Client) models.Campaign {
	campaign := models.Campaign{
		WorkspaceID:       s.workspace.ID,
		Name:              "Spring sale",
		Status:            models.CampaignDraft,
		ListID:            &s.list.ID,
		TemplateVersionID: &s.version.ID,
		FromAddress:       "news@acme.io",
		IdentityID:        &s.sender.ID,
		Region:            s.sender.Region,
	}
	check(model.Create(client.Context(), &campaign))

	return campaign
}

func campaignsPath(workspace *models.Workspace) string {
	return "/w/" + workspace.Slug + "/campaigns"
}

func campaignPath(workspace *models.Workspace, campaign *models.Campaign) string {
	return campaignsPath(workspace) + "/" + campaign.ID.String()
}

func TestMembersDraftAndLaunchCampaigns(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	member := tests.MemberOf(client, &s.workspace, models.Member)

	client.ActingAs(&member).PostJSON(campaignsPath(&s.workspace), s.wizard()).AssertRedirectContains(campaignsPath(&s.workspace) + "/")
	campaign := must(model.Related[models.Campaign](&s.workspace, "campaigns").First(ctx))
	if campaign.Status != models.CampaignDraft || campaign.FromAddress != "news@acme.io" || campaign.IdentityID == nil || *campaign.IdentityID != s.sender.ID {
		t.Errorf("campaign = %s %s %v", campaign.Status, campaign.FromAddress, campaign.IdentityID)
	}

	client.ActingAs(&member).PostJSON(campaignPath(&s.workspace, &campaign)+"/launches", nil).AssertRedirectContains(campaignPath(&s.workspace, &campaign))

	campaign = must(model.Find[models.Campaign](ctx, campaign.ID))
	if campaign.Status != models.CampaignSending || campaign.Total != 2 || campaign.StartedAt == nil {
		t.Errorf("campaign = %s %d %v", campaign.Status, campaign.Total, campaign.StartedAt)
	}
	recipients := must(model.Related[models.CampaignRecipient](&campaign, "recipients").OrderBy("email").Get(ctx))
	var emails []string
	for _, recipient := range recipients {
		emails = append(emails, recipient.Email)
		if recipient.Status != models.RecipientQueued || recipient.NextAttemptAt == nil {
			t.Errorf("recipient = %s %v", recipient.Status, recipient.NextAttemptAt)
		}
	}
	if !slices.Equal(emails, []string{"ana@example.com", "fay@example.com"}) {
		t.Errorf("emails = %v", emails)
	}

	index := client.ActingAs(&member).Get(campaignsPath(&s.workspace)).
		AssertInertia("campaigns/Index").
		AssertProp("campaigns.0.total", 2).
		AssertProp("lists.0.subscribed", 2)
	if len(index.Prop[[]any]("campaigns")) != 1 || len(index.Prop[[]any]("emails")) != 1 {
		t.Error("index lists the wrong campaigns or emails")
	}
	client.ActingAs(&member).Get(campaignPath(&s.workspace, &campaign)).
		AssertInertia("campaigns/Show").
		AssertProp("recipient_summary.all", 2).
		AssertProp("recipient_summary.queued", 2).
		AssertProp("recipient_rows.data.0.status", "queued")

	client.ActingAs(&s.owner).PostJSON(campaignPath(&s.workspace, &campaign)+"/launches", map[string]any{}).AssertInvalid("campaign")
	again := campaign
	check(actions.StartCampaign(ctx, &again, &s.sender))
	client.AssertDatabaseCount("campaign_recipients", 2)
}

func TestTheWizardOnlyTakesVerifiedSendersAndApprovedEmails(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	_, other := tests.Member(client, models.Owner)
	theirs := models.ContactList{WorkspaceID: other.ID, Name: "Theirs"}
	check(model.Create(ctx, &theirs))
	template := must(model.Query[models.Template]().First(ctx))
	unapproved := must(actions.SaveVersion(ctx, &template, actions.Draft{Subject: "New", HTML: `<a href="{{ unsubscribe_url }}">Leave</a>`}, actions.Author{}))

	for field, value := range map[string]any{
		"from_address":        "news@elsewhere.io",
		"template_version_id": unapproved.ID,
		"list_id":             theirs.ID,
		"scheduled_at":        "2020-01-01T00:00:00Z",
	} {
		form := s.wizard()
		form[field] = value
		client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), form).AssertInvalid(field)
	}
	client.AssertDatabaseCount("campaigns", 0)
}

func TestScheduledCampaignsStartWhenTheirTimeComes(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	campaign := s.draft(client)
	at := date.Now(ctx).Add(time.Hour)
	check(model.Update(ctx, &campaign, db.Values{"scheduled_at": at}))

	client.ActingAs(&s.owner).PostJSON(campaignPath(&s.workspace, &campaign)+"/launches", nil).AssertRedirectContains(campaignPath(&s.workspace, &campaign))
	check(actions.LaunchDueCampaigns(ctx))
	if campaign = must(model.Find[models.Campaign](ctx, campaign.ID)); campaign.Status != models.CampaignScheduled || campaign.Total != 0 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Total)
	}

	client.Travel(2 * time.Hour)
	check(actions.LaunchDueCampaigns(client.Context()))
	if campaign = must(model.Find[models.Campaign](ctx, campaign.ID)); campaign.Status != models.CampaignSending || campaign.Total != 2 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Total)
	}
}

func TestAScheduledCampaignWhoseSenderLapsedPauses(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	campaign := s.draft(client)
	check(model.Update(ctx, &campaign, db.Values{"status": models.CampaignScheduled, "scheduled_at": date.Now(ctx).Add(time.Minute)}))
	check(model.Update(ctx, &s.sender, db.Values{"status": models.IdentityFailed}))

	client.Travel(2 * time.Minute)
	check(actions.LaunchDueCampaigns(client.Context()))

	if campaign = must(model.Find[models.Campaign](ctx, campaign.ID)); campaign.Status != models.CampaignPaused || campaign.Total != 0 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Total)
	}
}

func TestACampaignToNobodyCompletesAtOnce(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	empty := models.ContactList{WorkspaceID: s.workspace.ID, Name: "Empty"}
	check(model.Create(ctx, &empty))
	campaign := s.draft(client)
	check(model.Update(ctx, &campaign, db.Values{"list_id": empty.ID}))

	client.ActingAs(&s.owner).PostJSON(campaignPath(&s.workspace, &campaign)+"/launches", nil).AssertRedirectContains(campaignPath(&s.workspace, &campaign))

	if campaign = must(model.Find[models.Campaign](ctx, campaign.ID)); campaign.Status != models.CampaignCompleted || campaign.Total != 0 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Total)
	}
}

func (s *campaignSetup) sending(client *laraveltest.Client, emails ...string) models.Campaign {
	for _, email := range emails {
		join(client, &s.list, email)
	}
	campaign := s.draft(client)
	check(actions.StartCampaign(client.Context(), &campaign, &s.sender))

	return campaign
}

func recipientOf(client *laraveltest.Client, campaign *models.Campaign, email string) models.CampaignRecipient {
	return must(model.Related[models.CampaignRecipient](campaign, "recipients").WhereEq("email", email).First(client.Context()))
}

func reloadCampaign(client *laraveltest.Client, campaign *models.Campaign) models.Campaign {
	return must(model.Find[models.Campaign](client.Context(), campaign.ID))
}

func TestTheOverviewCountsWhoLeftBecauseOfACampaign(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(campaigns.Feed(client.Context()))
	// Both recipients are handed over, so the campaign has completed: a pause puts it back on the card.
	campaign = reloadCampaign(client, &campaign)
	check(model.Update(client.Context(), &campaign, db.Values{"status": models.CampaignPaused}))
	client.Travel(time.Minute)
	ana := must(model.Query[models.Contact]().WhereEq("email", "ana@example.com").First(client.Context()))
	check(audience.Unsubscribe(client.Context(), &s.list, &ana, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true}))

	client.ActingAs(&s.owner).Get("/w/"+s.workspace.Slug+"/overview").AssertProp("sending.0.unsubscribed", 1)
	client.ActingAs(&s.owner).Get("/w/"+s.workspace.Slug+"/campaigns/"+campaign.ID.String()).AssertProp("results.unsubscribed", 1)
}

func TestThePacerSendsMarketingMailAndCompletesTheCampaign(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)

	check(campaigns.Feed(client.Context()))

	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 2 {
		t.Fatalf("sent = %d", len(sent))
	}
	email := sent[0]
	if email.ConfigurationSet != "sesame-"+s.workspace.Slug+"-mktg" || email.Subject != "Spring is here" {
		t.Errorf("email = %s %s", email.ConfigurationSet, email.Subject)
	}
	unsubscribe := email.Headers[0]
	if unsubscribe[0] != "List-Unsubscribe" || !strings.HasPrefix(unsubscribe[1], "<") || !strings.Contains(unsubscribe[1], "/u/") {
		t.Errorf("unsubscribe = %v", unsubscribe)
	}
	if email.Headers[1][1] != "List-Unsubscribe=One-Click" {
		t.Errorf("one-click = %v", email.Headers[1])
	}
	html := strings.NewReplacer("&#x2f;", "/", "&#x2F;", "/", "&amp;", "&").Replace(*email.HTML)
	if !strings.Contains(html, strings.Trim(unsubscribe[1], "<>")) {
		t.Errorf("html = %s", *email.HTML)
	}
	recipient := recipientOf(client, &campaign, email.To[0])
	if !slices.Contains(email.Tags, [2]string{"sesame_recipient", recipient.ID.String()}) || !slices.Contains(email.Tags, [2]string{"sesame_campaign", campaign.ID.String()}) {
		t.Errorf("tags = %v", email.Tags)
	}
	if recipient.Status != models.RecipientSent || recipient.SesMessageID == nil {
		t.Errorf("recipient = %s %v", recipient.Status, recipient.SesMessageID)
	}

	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignCompleted || campaign.Sent != 2 || campaign.CompletedAt == nil {
		t.Errorf("campaign = %s %d %v", campaign.Status, campaign.Sent, campaign.CompletedAt)
	}
}

func TestThePacerKeepsToTheCampaignRate(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil@example.com")
	check(model.Update(client.Context(), &campaign, db.Values{"rate": 1.0}))
	client.Freeze()
	fake := tests.FakeAWS(client)

	check(campaigns.Feed(client.Context()))
	check(campaigns.Feed(client.Context()))
	if len(fake.Sent()) != 1 {
		t.Errorf("sent = %d, want 1", len(fake.Sent()))
	}

	client.Travel(2 * time.Second)
	check(campaigns.Feed(client.Context()))
	if len(fake.Sent()) != 2 {
		t.Errorf("sent = %d, want 2", len(fake.Sent()))
	}
}

func TestThrottledSendsRetryOnTheSendQueueThenFail(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+throttle@example.com")

	// The feeder's run is the first try; each throttle releases the job to try again later.
	check(campaigns.Feed(client.Context()))
	gil := recipientOf(client, &campaign, "gil+throttle@example.com")
	if gil.Status != models.RecipientSending || gil.MessageID == nil {
		t.Fatalf("gil = %s %v", gil.Status, gil.MessageID)
	}
	for range 4 {
		queuetest.Attempt(t, client.Context(), jobs.SendMessage{MessageID: *gil.MessageID}).AssertReleased()
	}
	queuetest.Attempt(t, client.Context(), jobs.SendMessage{MessageID: *gil.MessageID}).AssertSucceeded()

	gil = recipientOf(client, &campaign, "gil+throttle@example.com")
	if gil.Status != models.RecipientFailed || gil.LastError == nil || *gil.LastError != "throttled" {
		t.Errorf("gil = %s %v", gil.Status, gil.LastError)
	}
	if campaign = reloadCampaign(client, &campaign); campaign.Status != models.CampaignCompleted || campaign.Sent != 2 || campaign.Failed != 1 {
		t.Errorf("campaign = %s %d %d", campaign.Status, campaign.Sent, campaign.Failed)
	}
}

func TestCampaignEmailsAreMessagesThatTakeTheRegionsSendSlots(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)

	check(campaigns.Feed(client.Context()))

	messages := must(model.Query[models.Message]().WhereEq("source", models.FromCampaign).OrderBy("send_after").Get(client.Context()))
	if len(messages) != 2 {
		t.Fatalf("messages = %d", len(messages))
	}
	for _, message := range messages {
		recipient := must(model.Find[models.CampaignRecipient](client.Context(), *message.CampaignRecipientID))
		if recipient.CampaignID != campaign.ID || recipient.MessageID == nil || *recipient.MessageID != message.ID {
			t.Errorf("recipient = %v %v", recipient.CampaignID, recipient.MessageID)
		}
		if message.State != models.Accepted {
			t.Errorf("message = %s", message.State)
		}
	}
	if !messages[1].SendAfter.After(*messages[0].SendAfter) {
		t.Errorf("slots = %v %v", messages[0].SendAfter, messages[1].SendAfter)
	}
}

func TestACampaignInTheSandboxOnlyReachesVerifiedAddresses(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	must(model.Query[models.ConnectionRegion]().WhereEq("id", s.sender.ConnectionRegionID).Update(client.Context(), db.Values{"status": models.RegionSandbox}))

	check(campaigns.Feed(client.Context()))

	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}
	ana := recipientOf(client, &campaign, "ana@example.com")
	if ana.Status != models.RecipientFailed || ana.LastError == nil || !strings.Contains(*ana.LastError, "sandbox") {
		t.Errorf("ana = %s %v", ana.Status, ana.LastError)
	}
}

func TestRejectedAndAmbiguousSendsAreNeverRetried(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+reject@example.com", "hal+timeout@example.com")

	check(campaigns.Feed(client.Context()))
	client.Travel(time.Hour)
	check(campaigns.Feed(client.Context()))

	if status := recipientOf(client, &campaign, "gil+reject@example.com").Status; status != models.RecipientFailed {
		t.Errorf("gil = %s", status)
	}
	if status := recipientOf(client, &campaign, "hal+timeout@example.com").Status; status != models.RecipientUncertain {
		t.Errorf("hal = %s", status)
	}
	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 4 {
		t.Errorf("calls = %d", calls)
	}
	if campaign = reloadCampaign(client, &campaign); campaign.Status != models.CampaignCompleted || campaign.Sent != 2 || campaign.Failed != 1 || campaign.Uncertain != 1 {
		t.Errorf("campaign = %s %d %d %d", campaign.Status, campaign.Sent, campaign.Failed, campaign.Uncertain)
	}
}

func TestPeopleWhoLeaveAfterLaunchAreSkipped(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	ana := must(model.Related[models.Contact](&s.workspace, "contacts").WhereEq("email", "ana@example.com").First(client.Context()))
	check(audience.Unsubscribe(client.Context(), &s.list, &ana, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true}))

	check(campaigns.Feed(client.Context()))

	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 1 || sent[0].To[0] != "fay@example.com" {
		t.Errorf("sent = %v", sent)
	}
	if status := recipientOf(client, &campaign, "ana@example.com").Status; status != models.RecipientSkipped {
		t.Errorf("ana = %s", status)
	}
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignCompleted {
		t.Errorf("campaign = %s", status)
	}
}

func TestAPausedWorkspacePausesItsCampaigns(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(model.Update(client.Context(), &s.workspace, db.Values{"sending_status": models.Paused}))

	check(campaigns.Feed(client.Context()))

	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignPaused {
		t.Errorf("campaign = %s", status)
	}
}

func TestLosingMarketingPausesRunningCampaigns(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"BILLING": "creem", "CREEM_PRODUCTS": "send_monthly=prod_send"}))
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(model.Update(client.Context(), &s.workspace, db.Values{"trial_ends_at": client.Now().Add(-time.Hour)}))
	check(model.Create(client.Context(), &models.BillingSubscription{
		WorkspaceID: s.workspace.ID,
		Plan:        models.PlanSend,
		Interval:    models.Monthly,
		Status:      models.SubscriptionActive,
		ProductID:   "prod_send",
	}))

	check(campaigns.Feed(client.Context()))

	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}
	paused := reloadCampaign(client, &campaign)
	if paused.Status != models.CampaignPaused || paused.PauseReason == nil || !strings.HasPrefix(*paused.PauseReason, "Paused: plan changed") {
		t.Errorf("campaign = %s, %v", paused.Status, paused.PauseReason)
	}
}

func TestASendThatNeverSettledBecomesUncertain(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	stuck := recipientOf(client, &campaign, "ana@example.com")
	check(model.Update(client.Context(), &stuck, db.Values{"status": models.RecipientSending}))

	client.Travel(time.Hour)
	check(campaigns.Feed(client.Context()))

	if status := recipientOf(client, &campaign, "ana@example.com").Status; status != models.RecipientUncertain {
		t.Errorf("ana = %s", status)
	}
	if sent := len(tests.FakeAWS(client).Sent()); sent != 1 {
		t.Errorf("sent = %d", sent)
	}
}

func TestMembersPauseResumeAndCancelCampaigns(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	member := tests.MemberOf(client, &s.workspace, models.Member)
	campaign := s.sending(client)
	path := campaignPath(&s.workspace, &campaign)
	fake := tests.FakeAWS(client)

	client.ActingAs(&member).PostJSON(path+"/pause", nil).AssertRedirectContains(path)
	if paused := reloadCampaign(client, &campaign); paused.Status != models.CampaignPaused || paused.PausedBy == nil || *paused.PausedBy != member.ID {
		t.Errorf("paused = %s %v", paused.Status, paused.PausedBy)
	}
	client.ActingAs(&member).Get("/w/"+s.workspace.Slug+"/overview").
		AssertProp("sending.0.status", "paused").
		AssertProp("sending.0.remaining", 2)
	check(campaigns.Feed(client.Context()))
	if calls := fake.CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}

	client.ActingAs(&member).DeleteJSON(path+"/pause", nil).AssertRedirectContains(path)
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignSending {
		t.Errorf("resumed = %s", status)
	}

	client.ActingAs(&s.owner).PostJSON(path+"/cancellations", nil).AssertRedirectContains(path)
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignCancelled {
		t.Errorf("cancelled = %s", status)
	}
	if status := recipientOf(client, &campaign, "ana@example.com").Status; status != models.RecipientCancelled {
		t.Errorf("ana = %s", status)
	}
	check(campaigns.Feed(client.Context()))
	if calls := fake.CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}
	client.ActingAs(&s.owner).DeleteJSON(path+"/pause", map[string]any{}).AssertInvalid("campaign")
}

func TestFailedRecipientsCanBeRetriedOrDiscarded(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+reject@example.com")
	path := campaignPath(&s.workspace, &campaign)
	check(campaigns.Feed(client.Context()))
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignCompleted {
		t.Errorf("campaign = %s", status)
	}
	page := client.ActingAs(&s.owner).Get(path+"?recipient_status=failed").
		AssertProp("recipient_summary.failed", 1).
		AssertProp("recipient_rows.data.0.email", "gil+reject@example.com").
		AssertProp("recipient_rows.data.0.status", "failed")
	if rows := page.Prop[[]any]("recipient_rows.data"); len(rows) != 1 {
		t.Errorf("failed recipient rows = %d; want 1", len(rows))
	}

	client.ActingAs(&s.owner).PostJSON(path+"/retries", nil).AssertRedirectContains(path)
	if retried := reloadCampaign(client, &campaign); retried.Status != models.CampaignSending || retried.Failed != 0 {
		t.Errorf("retried = %s %d", retried.Status, retried.Failed)
	}
	if status := recipientOf(client, &campaign, "gil+reject@example.com").Status; status != models.RecipientQueued {
		t.Errorf("gil = %s", status)
	}
	check(campaigns.Feed(client.Context()))
	if failed := reloadCampaign(client, &campaign).Failed; failed != 1 {
		t.Errorf("failed = %d", failed)
	}

	client.ActingAs(&s.owner).PostJSON(path+"/discards", nil).AssertRedirectContains(path)
	if discarded := reloadCampaign(client, &campaign); discarded.Status != models.CampaignCompleted || discarded.Sent != 2 || discarded.Failed != 0 {
		t.Errorf("discarded = %s %d %d", discarded.Status, discarded.Sent, discarded.Failed)
	}
	if status := recipientOf(client, &campaign, "gil+reject@example.com").Status; status != models.RecipientSkipped {
		t.Errorf("gil = %s", status)
	}
}

func TestThePaceCanBeChangedWhileSending(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	path := campaignPath(&s.workspace, &campaign)

	client.ActingAs(&s.owner).PutJSON(path, map[string]any{"rate": 0}).AssertInvalid("rate")
	client.ActingAs(&s.owner).PutJSON(path, map[string]any{"rate": 2.5}).AssertRedirectContains(path)
	if rate := reloadCampaign(client, &campaign).Rate; rate != 2.5 {
		t.Errorf("rate = %v", rate)
	}
	client.ActingAs(&s.owner).Get(path).AssertProp("send_rate", 14.0*0.9)
}

func TestAnEventFromSESSettlesAnUncertainSend(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(campaigns.Feed(client.Context()))
	ana := recipientOf(client, &campaign, "ana@example.com")
	check(model.Update(client.Context(), &ana, db.Values{"status": models.RecipientUncertain}))
	message := must(model.Find[models.Message](client.Context(), *ana.MessageID))
	check(model.Update(client.Context(), &message, db.Values{"state": models.Uncertain}))
	check(models.FinishCampaignIfDone(client.Context(), campaign.ID))
	if uncertain := reloadCampaign(client, &campaign).Uncertain; uncertain != 1 {
		t.Errorf("uncertain = %d", uncertain)
	}

	deliverEvents(client)

	if status := recipientOf(client, &campaign, "ana@example.com").Status; status != models.RecipientSent {
		t.Errorf("ana = %s", status)
	}
	if message = must(model.Find[models.Message](client.Context(), message.ID)); message.State != models.Accepted {
		t.Errorf("message = %s", message.State)
	}
	if campaign = reloadCampaign(client, &campaign); campaign.Sent != 2 || campaign.Uncertain != 0 {
		t.Errorf("campaign = %d %d", campaign.Sent, campaign.Uncertain)
	}
}

func TestDeletingASenderPausesTheCampaignsWaitingOnIt(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	s := setupCampaign(client)
	campaign := s.draft(client)
	check(model.Update(client.Context(), &campaign, db.Values{"status": models.CampaignScheduled}))
	path := "/w/" + s.workspace.Slug + "/identities/" + s.sender.ID.String()

	client.ActingAs(&s.owner).Get(path).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("selected.campaigns", 1).Etc() }).
		AssertProp("selected.campaigns.0.name", "Spring sale")
	client.ActingAs(&s.owner).DeleteJSON(path, nil).AssertRedirectContains("/identities")

	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignPaused {
		t.Errorf("status = %s", status)
	}
}

func TestMembersLaunchACampaignAsTheySaveIt(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	member := tests.MemberOf(client, &s.workspace, models.Member)
	sheet := s.wizard()
	sheet["launch"] = true

	client.ActingAs(&member).PostJSON(campaignsPath(&s.workspace), sheet).AssertRedirectContains(campaignsPath(&s.workspace) + "/")

	campaign := must(model.Related[models.Campaign](&s.workspace, "campaigns").First(client.Context()))
	if campaign.Status != models.CampaignSending || campaign.Total != 2 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Total)
	}
}

func TestRepliesToACampaignComeBackToTheChosenInbox(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	inbox := models.Inbox{WorkspaceID: s.workspace.ID, IdentityID: s.sender.ID, Name: "Hello", LocalPart: "hello"}
	check(model.Create(ctx, &inbox))
	_, other := tests.Member(client, models.Owner)
	theirs := models.Inbox{WorkspaceID: other.ID, IdentityID: tests.VerifiedDomain(client, &other, "other.io").ID, Name: "Theirs", LocalPart: "hello"}
	check(model.Create(ctx, &theirs))
	as := client.ActingAs(&s.owner)
	form := s.wizard()

	form["reply_inbox_id"] = theirs.ID
	as.PostJSON(campaignsPath(&s.workspace), form).AssertInvalid("reply_inbox_id")
	form["reply_inbox_id"] = inbox.ID
	as.PostJSON(campaignsPath(&s.workspace), form).AssertRedirectContains("/campaigns/")

	campaign := must(model.Related[models.Campaign](&s.workspace, "campaigns").First(ctx))
	if campaign.ReplyInboxID == nil || *campaign.ReplyInboxID != inbox.ID {
		t.Fatalf("reply inbox = %v", campaign.ReplyInboxID)
	}
	as.Get(campaignsPath(&s.workspace)).
		AssertProp("reply_inbox_id", inbox.ID.String()).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("inboxes", 1).Etc() })

	check(actions.StartCampaign(ctx, &campaign, &s.sender))
	check(campaigns.Feed(ctx))
	if sent := tests.FakeAWS(client).Sent(); !slices.Equal(sent[0].ReplyTo, []string{"hello+k" + campaign.ID.String() + "@in.acme.io"}) {
		t.Errorf("reply to = %v", sent[0].ReplyTo)
	}
}

func TestRetryingFailedRecipientsDispatchesCampaignFeed(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, workspace := tests.Member(client, models.Owner)
	sender := tests.VerifiedDomain(client, &workspace, "acme.io")
	campaign := models.Campaign{
		WorkspaceID: workspace.ID,
		IdentityID:  &sender.ID,
		Name:        "Retry me",
		FromAddress: "news@acme.io",
		Status:      models.CampaignCompleted,
		Total:       1,
		Failed:      1,
	}
	check(model.Create(ctx, &campaign))
	recipient := models.CampaignRecipient{
		CampaignID:  campaign.ID,
		WorkspaceID: workspace.ID,
		Email:       "ana@example.com",
		Status:      models.RecipientFailed,
		LastError:   new("temporary"),
	}
	check(model.Create(ctx, &recipient))

	q := queuetest.New(client)
	retried, err := actions.RetryFailedRecipients(ctx, &campaign)
	check(err)
	if retried != 1 {
		t.Fatalf("retried = %d", retried)
	}
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignSending {
		t.Errorf("status = %s", status)
	}
	q.AssertPushed(func(job queuetest.Job[campaigns.FeedCampaign]) bool {
		return job.Job.CampaignID == campaign.ID
	})
}

func TestShowingAScheduledRelayedCampaignWithoutAListSucceeds(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	soon := date.Now(client.Context()).Add(time.Hour)
	campaign := models.Campaign{
		WorkspaceID: s.workspace.ID,
		IdentityID:  &s.sender.ID,
		RelayKey:    new("relay-1"),
		Name:        "Relayed",
		FromAddress: "news@acme.io",
		Status:      models.CampaignScheduled,
		ScheduledAt: &soon,
		Total:       5,
	}
	check(model.Create(client.Context(), &campaign))

	client.ActingAs(&s.owner).Get(campaignPath(&s.workspace, &campaign)).AssertOK()
}

func TestDeletingASendingCampaignStopsItAndFreesItsListAndTemplate(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	ctx := client.Context()
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(campaigns.Feed(ctx))
	queued := must(model.Query[models.Message]().WhereEq("source", models.FromCampaign).Get(ctx))
	if len(queued) == 0 {
		t.Fatal("nothing was queued")
	}
	owner := client.ActingAs(&s.owner)
	listPath := "/w/" + s.workspace.Slug + "/contact-lists/" + s.list.ID.String()
	template := must(model.Find[models.Template](ctx, s.version.TemplateID))
	ana := must(model.Query[models.Contact]().WhereEq("email", "ana@example.com").First(ctx))
	leave := must(audience.UnsubscribeURL(ctx, &ana, &s.list))
	owner.DeleteJSON(listPath, nil).AssertInvalid("campaigns")
	owner.DeleteJSON(templatePath(&s.workspace, &template), nil).AssertInvalid("campaigns")

	owner.DeleteJSON(campaignPath(&s.workspace, &campaign), nil).AssertRedirectContains("/campaigns")

	for _, message := range queued {
		check(jobs.SendMessage{MessageID: message.ID}.Handle(ctx))
		if state := must(model.Find[models.Message](ctx, message.ID)).State; state != models.Cancelled {
			t.Errorf("message = %s", state)
		}
	}
	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}
	if left := must(model.Query[models.TransientPayload]().Count(ctx)); left != 0 {
		t.Errorf("%d emails kept their content", left)
	}
	if again := must(campaigns.FeedOne(ctx, campaign.ID)); again != 0 {
		t.Errorf("feeds again in %s", again)
	}
	client.AssertDatabaseCount("campaign_recipients", 0)

	owner.DeleteJSON(listPath, nil).AssertRedirectContains("/contact-lists")
	owner.DeleteJSON(templatePath(&s.workspace, &template), nil).AssertRedirectContains("/templates")
	client.Get(leave).AssertOK().AssertProp("status", "unsubscribed")
	client.Post(leave, nil).AssertOK()
}

func TestCancellingACampaignCancelsItsQueuedEmails(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	ctx := client.Context()
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(campaigns.Feed(ctx))

	queued := func() int {
		return must(model.Query[models.Message]().WhereEq("state", models.Queued).WhereEq("source", models.FromCampaign).Count(ctx))
	}
	if queued() == 0 {
		t.Fatal("nothing was queued")
	}

	client.ActingAs(&s.owner).PostJSON(campaignPath(&s.workspace, &campaign)+"/cancellations", nil)

	if left := queued(); left != 0 {
		t.Errorf("%d still queued", left)
	}
	if left := must(model.Query[models.CampaignRecipient]().WhereEq("status", models.RecipientSending).Count(ctx)); left != 0 {
		t.Errorf("%d recipients still sending", left)
	}
}

func TestACampaignASegmentAsksAboutStays(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(model.Create(ctx, &models.Segment{
		WorkspaceID: s.workspace.ID, ListID: s.list.ID, Name: "Quiet ones",
		Filter: db.NewJSON(models.Filter{Conditions: []models.Condition{{Field: "campaign", Op: "not_opened", Value: campaign.ID.String()}}}),
	}))

	client.ActingAs(&s.owner).DeleteJSON(campaignPath(&s.workspace, &campaign), nil).AssertInvalid("campaign")
	client.AssertDatabaseCount("campaigns", 1)
}

func TestRetryingWhileSendingKeepsOneFeeder(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	ctx := client.Context()
	must(model.Query[models.CampaignRecipient]().
		WhereEq("campaign_id", campaign.ID).
		WhereEq("email", "ana@example.com").
		Update(ctx, db.Values{"status": models.RecipientFailed}))

	retried := must(actions.RetryFailedRecipients(ctx, &campaign))

	if retried != 1 {
		t.Errorf("retried = %d", retried)
	}
	// The one starting the campaign pushed.
	s.queued.AssertPushedTimes[campaigns.FeedCampaign](1)
}
