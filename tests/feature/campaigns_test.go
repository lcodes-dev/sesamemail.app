package feature_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/audience"
	"app/models"
	"app/tests"
)

type campaignSetup struct {
	owner     models.User
	workspace models.Workspace
	sender    models.Identity
	list      models.ContactList
	version   models.TemplateVersion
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
	queuetest.New(client)
	must2(audience.Subscribe(ctx, &list, audience.NewMember{Email: "bo@example.com"}, audience.Consent{Kind: models.ConsentAPI}))
	for _, email := range []string{"ana@example.com", "fay@example.com", "eve@example.com"} {
		join(client, &list, email)
	}
	dee := join(client, &list, "dee@example.com")
	check(model.Update(ctx, &dee, db.Values{"status": models.ContactBounced}))
	cy := join(client, &list, "cy@example.com")
	check(audience.Unsubscribe(ctx, &list, &cy, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true}))
	check(models.Suppress(ctx, workspace.ID, "eve@example.com", models.Manual, "test", nil))

	template := models.Template{WorkspaceID: workspace.ID, Name: "Spring", Slug: "spring", Kind: models.TemplateMarketing}
	check(model.Create(ctx, &template))
	version := must(actions.SaveVersion(ctx, &template, actions.Draft{
		Subject: "Spring is here",
		HTML:    `<p>Hi {{ first_name }}</p><a href="{{ unsubscribe_url }}">Leave</a>`,
	}, models.SourceUI, nil))
	check(actions.Approve(ctx, &template, &version, &owner))

	return campaignSetup{owner: owner, workspace: workspace, sender: sender, list: list, version: version}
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
		ListID:            s.list.ID,
		TemplateVersionID: s.version.ID,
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

func TestDevelopersDraftCampaignsAndCampaignManagersLaunchThem(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	developer := tests.MemberOf(client, &s.workspace, models.Developer)

	client.ActingAs(&developer).PostJSON(campaignsPath(&s.workspace), s.wizard()).AssertRedirectContains(campaignsPath(&s.workspace) + "/")
	campaign := must(model.Related[models.Campaign](&s.workspace, "campaigns").First(ctx))
	if campaign.Status != models.CampaignDraft || campaign.FromAddress != "news@acme.io" || campaign.IdentityID == nil || *campaign.IdentityID != s.sender.ID {
		t.Errorf("campaign = %s %s %v", campaign.Status, campaign.FromAddress, campaign.IdentityID)
	}

	client.ActingAs(&developer).PostJSON(campaignPath(&s.workspace, &campaign)+"/launches", nil).AssertForbidden()
	client.ActingAs(&s.owner).PostJSON(campaignPath(&s.workspace, &campaign)+"/launches", nil).AssertRedirectContains(campaignPath(&s.workspace, &campaign))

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

	index := client.ActingAs(&developer).Get(campaignsPath(&s.workspace)).
		AssertInertia("campaigns/Index").
		AssertProp("campaigns.0.total", 2)
	if len(index.Prop[[]any]("campaigns")) != 1 || len(index.Prop[[]any]("emails")) != 1 {
		t.Error("index lists the wrong campaigns or emails")
	}
	client.ActingAs(&developer).Get(campaignPath(&s.workspace, &campaign)).
		AssertInertia("campaigns/Show").
		AssertProp("recipients.0.count", 2).
		AssertProp("can_launch", false)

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
	unapproved := must(actions.SaveVersion(ctx, &template, actions.Draft{Subject: "New", HTML: `<a href="{{ unsubscribe_url }}">Leave</a>`}, models.SourceUI, nil))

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
	at := time.Now().Add(time.Hour)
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
	check(model.Update(ctx, &campaign, db.Values{"status": models.CampaignScheduled, "scheduled_at": time.Now().Add(time.Minute)}))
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

func TestThePacerSendsMarketingMailAndCompletesTheCampaign(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)

	check(audience.Pace(client.Context()))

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

	check(audience.Pace(client.Context()))
	check(audience.Pace(client.Context()))
	if len(fake.Sent()) != 1 {
		t.Errorf("sent = %d, want 1", len(fake.Sent()))
	}

	client.Travel(2 * time.Second)
	check(audience.Pace(client.Context()))
	if len(fake.Sent()) != 2 {
		t.Errorf("sent = %d, want 2", len(fake.Sent()))
	}
}

func TestThrottledSendsRetryThreeTimesThenFail(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+throttle@example.com")

	check(audience.Pace(client.Context()))
	for attempts, wait := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute} {
		if gil := recipientOf(client, &campaign, "gil+throttle@example.com"); gil.Status != models.RecipientQueued || gil.Attempts != attempts+1 {
			t.Errorf("gil = %s %d", gil.Status, gil.Attempts)
		}
		check(audience.Pace(client.Context()))
		if gil := recipientOf(client, &campaign, "gil+throttle@example.com"); gil.Attempts != attempts+1 {
			t.Errorf("retried early: %d", gil.Attempts)
		}
		client.Travel(wait)
		check(audience.Pace(client.Context()))
	}

	gil := recipientOf(client, &campaign, "gil+throttle@example.com")
	if gil.Status != models.RecipientFailed || gil.LastError == nil || *gil.LastError != "throttled" {
		t.Errorf("gil = %s %v", gil.Status, gil.LastError)
	}
	if campaign = reloadCampaign(client, &campaign); campaign.Status != models.CampaignCompleted || campaign.Sent != 2 || campaign.Failed != 1 {
		t.Errorf("campaign = %s %d %d", campaign.Status, campaign.Sent, campaign.Failed)
	}
}

func TestRejectedAndAmbiguousSendsAreNeverRetried(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+reject@example.com", "hal+timeout@example.com")

	check(audience.Pace(client.Context()))
	client.Travel(time.Hour)
	check(audience.Pace(client.Context()))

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

	check(audience.Pace(client.Context()))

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

	check(audience.Pace(client.Context()))

	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("calls = %d", calls)
	}
	if status := reloadCampaign(client, &campaign).Status; status != models.CampaignPaused {
		t.Errorf("campaign = %s", status)
	}
}

func TestASendThatNeverSettledBecomesUncertain(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client)
	stuck := recipientOf(client, &campaign, "ana@example.com")
	check(model.Update(client.Context(), &stuck, db.Values{"status": models.RecipientSending}))

	client.Travel(time.Hour)
	check(audience.Pace(client.Context()))

	if status := recipientOf(client, &campaign, "ana@example.com").Status; status != models.RecipientUncertain {
		t.Errorf("ana = %s", status)
	}
	if sent := len(tests.FakeAWS(client).Sent()); sent != 1 {
		t.Errorf("sent = %d", sent)
	}
}
