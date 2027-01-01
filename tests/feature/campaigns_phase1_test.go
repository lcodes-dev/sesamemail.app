package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/audience"
	"app/campaigns"
	"app/models"
	"app/tests"
)

func TestCampaignsCanBeSavedAsDraftsAndEdited(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	owner := client.ActingAs(&s.owner)

	form := s.wizard()
	form["launch"] = false
	owner.PostJSON(campaignsPath(&s.workspace), form).AssertRedirectContains(campaignsPath(&s.workspace) + "/")

	campaign := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).First(ctx))
	if campaign.Status != models.CampaignDraft || campaign.StartedAt != nil || campaign.Total != 0 {
		t.Fatalf("draft campaign = %s %v %d", campaign.Status, campaign.StartedAt, campaign.Total)
	}

	check(model.Update(ctx, &s.sender, db.Values{"pace": models.AggressivePace}))
	update := map[string]any{
		"name":                "Spring sale, edited",
		"list_id":             s.list.ID,
		"from_address":        "news@acme.io",
		"template_version_id": s.version.ID,
		"subject_override":    "A new subject",
		"skip_unengaged":      false,
		"subject_test": map[string]any{
			"subjects": []string{"First subject", "Second subject"},
			"hours":    2,
			"by":       "clicks",
		},
		"link_tags": map[string]any{
			"mode": "missing", "source": "newsletter", "medium": "email", "campaign": "spring",
			"positions": true, "everywhere": false,
		},
		"publish": true,
		"pace":    map[string]any{"name": "conservative", "for_sender": false},
	}
	path := campaignPath(&s.workspace, &campaign)
	owner.PutJSON(path+"/draft", update).AssertRedirectContains(path)

	campaign = reloadCampaign(client, &campaign)
	if campaign.Name != "Spring sale, edited" || campaign.SubjectOverride == nil || *campaign.SubjectOverride != "A new subject" ||
		campaign.SkipUnengaged == nil || *campaign.SkipUnengaged || campaign.PublishedAt == nil ||
		campaign.LinkTags == nil || campaign.LinkTags.V.Source != "newsletter" ||
		campaign.SubjectTest == nil || campaign.SubjectTest.V.By != models.ByClicks ||
		campaign.Pace == nil || *campaign.Pace != models.ConservativePace {
		t.Errorf("edited campaign = %+v", campaign)
	}
	if sender := must(model.Find[models.Identity](ctx, s.sender.ID)); sender.Pace == nil || *sender.Pace != models.AggressivePace {
		t.Errorf("sender pace = %v; want its own pace kept", sender.Pace)
	}
	variants := must(model.Related[models.CampaignVariant](&campaign, "variants").OrderBy("position").Get(ctx))
	if len(variants) != 2 || variants[0].Subject != "First subject" || variants[1].Subject != "Second subject" {
		t.Errorf("variants = %+v", variants)
	}

	update["name"] = "Spring sale again"
	update["subject_test"] = nil
	update["publish"] = false
	owner.PutJSON(path+"/draft", update).AssertRedirectContains(path)
	campaign = reloadCampaign(client, &campaign)
	if campaign.Name != "Spring sale again" || campaign.SubjectTest != nil || campaign.PublishedAt != nil {
		t.Errorf("second edit = %+v", campaign)
	}
	if count := must(model.Related[models.CampaignVariant](&campaign, "variants").Count(ctx)); count != 0 {
		t.Errorf("variants left = %d; want none", count)
	}

	page := owner.Get(path).AssertInertia("campaigns/Show").
		AssertProp("editable", true).
		AssertPropMissing("edit_options")
	page.ReloadOnly("edit_options").
		AssertProp("edit_options.lists.0.id", s.list.ID.String()).
		AssertProp("edit_options.emails.0.version_id", s.version.ID.String())
}

func TestScheduledCampaignsCanBeEditedRescheduledAndReverted(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	owner := client.ActingAs(&s.owner)
	campaign := s.draft(client)
	at := date.Now(ctx).Add(2 * time.Hour).Truncate(time.Second)
	check(model.Update(ctx, &campaign, db.Values{"scheduled_at": at}))
	path := campaignPath(&s.workspace, &campaign)

	owner.PostJSON(path+"/launches", nil).AssertRedirectContains(path)
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignScheduled {
		t.Fatalf("status = %s; want scheduled", campaign.Status)
	}

	reschedule := s.wizard()
	reschedule["name"] = "Moved"
	newAt := at.Add(time.Hour)
	reschedule["scheduled_at"] = newAt
	owner.PutJSON(path+"/draft", reschedule).AssertRedirectContains(path)
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignScheduled || campaign.Name != "Moved" || campaign.ScheduledAt == nil ||
		!campaign.ScheduledAt.Equal(newAt) {
		t.Errorf("rescheduled campaign = %s %s %v", campaign.Status, campaign.Name, campaign.ScheduledAt)
	}
	jobs := s.queued.Pushed[actions.LaunchScheduledCampaign]()
	if len(jobs) != 2 || jobs[1].Job.CampaignID != campaign.ID {
		t.Errorf("launch jobs = %d; want one rescheduled job", len(jobs))
	}
	if rechecks := s.queued.Pushed[actions.RecheckLinks](); len(rechecks) != 2 || rechecks[1].Job.CampaignID != campaign.ID {
		t.Errorf("link rechecks = %d; want one for the rescheduled time", len(rechecks))
	}

	clear := s.wizard()
	clear["name"] = "Back to draft"
	clear["scheduled_at"] = nil
	owner.PutJSON(path+"/draft", clear).AssertRedirectContains(path)
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignDraft || campaign.ScheduledAt != nil {
		t.Fatalf("cleared campaign = %s %v", campaign.Status, campaign.ScheduledAt)
	}
	queuetest.Attempt(t, ctx, actions.LaunchScheduledCampaign{CampaignID: campaign.ID}).AssertSucceeded()
	if again := reloadCampaign(client, &campaign); again.Status != models.CampaignDraft || again.Total != 0 {
		t.Errorf("stale job changed campaign = %s %d", again.Status, again.Total)
	}

	sending := s.sending(client)
	sendingPath := campaignPath(&s.workspace, &sending)
	owner.PutJSON(sendingPath+"/draft", s.wizard()).AssertInvalid("campaign")
	if after := reloadCampaign(client, &sending); after.Name != "Spring sale" {
		t.Errorf("sending campaign was edited to %q", after.Name)
	}
}

func TestEditingAScheduledCampaignKeepsItsSegment(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	owner := client.ActingAs(&s.owner)

	segment := models.Segment{
		WorkspaceID: s.workspace.ID, ListID: s.list.ID, Name: "Ana only",
		Filter: db.NewJSON(models.Filter{
			Match:      models.MatchAll,
			Conditions: []models.Condition{{Field: "email", Op: "contains", Value: "ana"}},
		}),
	}
	check(model.Create(ctx, &segment))

	form := s.wizard()
	form["segment_id"] = segment.ID
	form["scheduled_at"] = date.Now(ctx).Add(2 * time.Hour).Truncate(time.Second)
	form["launch"] = true
	owner.PostJSON(campaignsPath(&s.workspace), form).AssertRedirectContains(campaignsPath(&s.workspace) + "/")
	campaign := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).First(ctx))
	if campaign.Status != models.CampaignScheduled || campaign.AudienceFilter == nil {
		t.Fatalf("scheduled campaign = %s %+v", campaign.Status, campaign.AudienceFilter)
	}

	edit := s.wizard()
	edit["name"] = "Ana only, edited"
	edit["segment_id"] = segment.ID
	edit["scheduled_at"] = campaign.ScheduledAt
	path := campaignPath(&s.workspace, &campaign)
	owner.PutJSON(path+"/draft", edit).AssertRedirectContains(path)
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignScheduled || campaign.AudienceFilter == nil ||
		len(campaign.AudienceFilter.V.Conditions) != 1 ||
		campaign.AudienceFilter.V.Conditions[0].Value != "ana" {
		t.Fatalf("edited scheduled campaign = %s %+v", campaign.Status, campaign.AudienceFilter)
	}

	client.Travel(3 * time.Hour)
	check(actions.LaunchDueCampaigns(client.Context()))
	campaign = reloadCampaign(client, &campaign)
	recipients := must(model.Related[models.CampaignRecipient](&campaign, "recipients").Get(ctx))
	if campaign.Status != models.CampaignSending || campaign.Total != 1 || len(recipients) != 1 ||
		recipients[0].Email != "ana@example.com" {
		t.Errorf("campaign = %s total %d recipients %+v", campaign.Status, campaign.Total, recipients)
	}
}

func TestCampaignsCanBeDuplicatedWithTheirSettingsAndVariants(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	owner := client.ActingAs(&s.owner)

	inbox := models.Inbox{WorkspaceID: s.workspace.ID, IdentityID: s.sender.ID, Name: "Hello", LocalPart: "hello"}
	check(model.Create(ctx, &inbox))
	check(model.Update(ctx, &s.sender, db.Values{"pace": models.AggressivePace}))

	form := s.wizard()
	form["name"] = strings.Repeat("x", 252)
	form["reply_inbox_id"] = inbox.ID
	form["subject_override"] = "Hello there"
	form["skip_unengaged"] = false
	form["link_tags"] = map[string]any{
		"mode": "missing", "source": "newsletter", "medium": "email", "campaign": "spring",
		"positions": true, "everywhere": false,
	}
	form["publish"] = true
	form["pace"] = map[string]any{"name": "conservative", "for_sender": false}
	form["subject_test"] = map[string]any{
		"subjects": []string{"One", "Two"},
		"hours":    2,
		"by":       "clicks",
	}
	form["launch"] = false
	owner.PostJSON(campaignsPath(&s.workspace), form).AssertRedirectContains(campaignsPath(&s.workspace) + "/")

	original := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).First(ctx))
	segment := models.Segment{
		WorkspaceID: s.workspace.ID, ListID: s.list.ID, Name: "VIP",
		Filter: db.NewJSON(models.Filter{Conditions: []models.Condition{{Field: "email", Op: "contains", Value: "example.com"}}}),
	}
	check(model.Create(ctx, &segment))
	filter := db.NewJSON(models.Filter{Conditions: []models.Condition{{Field: "email", Op: "contains", Value: "example.com"}}})
	variant := must(model.Related[models.CampaignVariant](&original, "variants").OrderBy("position").First(ctx))
	now := date.Now(ctx)
	check(model.Update(ctx, &original, db.Values{
		"status": models.CampaignCompleted, "started_at": now, "completed_at": now,
		"total": 10, "sent": 8, "failed": 1, "uncertain": 1,
		"pause_reason": "paused", "hold_reason": "held", "health_stop": models.HealthStopped,
		"sends_broken_links": true, "winner_variant_id": variant.ID,
		"segment_id": segment.ID, "audience_filter": filter,
		"scheduled_at": now.Add(time.Hour),
	}))
	original = reloadCampaign(client, &original)

	owner.PostJSON(campaignPath(&s.workspace, &original)+"/duplicates", nil).
		AssertRedirectContains(campaignsPath(&s.workspace) + "/")
	copied := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).WhereNe("id", original.ID).First(ctx))

	expectedName := []rune(original.Name + " (copy)")
	if len(expectedName) > 255 {
		expectedName = expectedName[:255]
	}
	if copied.Name != string(expectedName) || copied.Status != models.CampaignDraft {
		t.Errorf("copy = %q %s", copied.Name, copied.Status)
	}
	if copied.ListID == nil || *copied.ListID != *original.ListID ||
		copied.TemplateVersionID == nil || *copied.TemplateVersionID != *original.TemplateVersionID ||
		copied.IdentityID == nil || *copied.IdentityID != *original.IdentityID ||
		copied.FromAddress != original.FromAddress || copied.Region != original.Region ||
		copied.SubjectOverride == nil || *copied.SubjectOverride != "Hello there" ||
		copied.ReplyInboxID == nil || *copied.ReplyInboxID != inbox.ID ||
		copied.SkipUnengaged == nil || *copied.SkipUnengaged ||
		copied.LinkTags == nil || copied.LinkTags.V.Source != "newsletter" ||
		copied.SegmentID == nil || *copied.SegmentID != segment.ID ||
		copied.AudienceFilter == nil || len(copied.AudienceFilter.V.Conditions) != 1 ||
		copied.SubjectTest == nil || copied.SubjectTest.V.By != models.ByClicks ||
		copied.Pace == nil || *copied.Pace != models.ConservativePace ||
		copied.PublishedAt == nil {
		t.Errorf("copied settings = %+v", copied)
	}
	if copied.ScheduledAt != nil || copied.StartedAt != nil || copied.CompletedAt != nil || copied.Total != 0 ||
		copied.Sent != 0 || copied.Failed != 0 || copied.Uncertain != 0 || copied.PauseReason != nil ||
		copied.HoldReason != nil || copied.HealthStop != nil || copied.SendsBrokenLinks || copied.WinnerVariantID != nil {
		t.Errorf("copy kept old state = %+v", copied)
	}
	variants := must(model.Related[models.CampaignVariant](&copied, "variants").OrderBy("position").Get(ctx))
	if len(variants) != 2 || variants[0].Subject != "One" || variants[1].Subject != "Two" || variants[0].ID == variant.ID {
		t.Errorf("copied variants = %+v", variants)
	}

	relayed := models.Campaign{
		WorkspaceID: s.workspace.ID, Name: "Relayed", RelayKey: new("relay-1"), FromAddress: "news@acme.io",
		Status: models.CampaignDraft,
	}
	check(model.Create(ctx, &relayed))
	owner.PostJSON(campaignPath(&s.workspace, &relayed)+"/duplicates", nil).AssertInvalid("campaign")
	if count := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).Count(ctx)); count != 3 {
		t.Errorf("campaigns = %d; want original, copy and relayed", count)
	}
}

func TestCampaignsCanSendTestsWithTheirOwnSettings(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	owner := client.ActingAs(&s.owner)

	html := `<p>Hi {{ first_name }}</p><a href="https://acme.io/spring">Read</a><a href="{{ unsubscribe_url }}">Leave</a>`
	check(model.Update(ctx, &s.version, db.Values{"html": html}))
	ana := must(model.Query[models.Contact]().WhereEq("email", "ana@example.com").First(ctx))
	check(model.Update(ctx, &ana, db.Values{"name": "Ana Lima"}))

	form := s.wizard()
	form["launch"] = false
	form["subject_test"] = map[string]any{"subjects": []string{"First subject", "Second subject"}, "hours": 4, "by": "opens"}
	form["link_tags"] = map[string]any{
		"mode": "missing", "source": "newsletter", "medium": "email", "campaign": "spring",
		"positions": true, "everywhere": false,
	}
	owner.PostJSON(campaignsPath(&s.workspace), form).AssertRedirectContains(campaignsPath(&s.workspace) + "/")
	campaign := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).First(ctx))
	path := campaignPath(&s.workspace, &campaign)

	owner.PostJSON(path+"/test-sends", map[string]any{"email": "not-an-email"}).AssertInvalid("email")
	owner.PostJSON(path+"/test-sends", map[string]any{"email": "ANA@example.com"}).AssertRedirectContains(path)
	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 1 {
		t.Fatalf("sent = %d; want 1", len(sent))
	}
	email := sent[0]
	if email.From != "news@acme.io" || len(email.To) != 1 || email.To[0] != "ana@example.com" ||
		email.Subject != "[Test] First subject" {
		t.Errorf("test email = %s %v %s", email.From, email.To, email.Subject)
	}
	body := strings.NewReplacer("&amp;", "&").Replace(*email.HTML)
	if !strings.Contains(body, "Hi Ana") || !strings.Contains(body, "utm_source=newsletter") ||
		!strings.Contains(body, "utm_campaign=spring") {
		t.Errorf("test html = %s", body)
	}

	check(model.Update(ctx, &campaign, db.Values{"subject_override": "Custom subject"}))
	owner.PostJSON(path+"/test-sends", map[string]any{"email": "stranger@example.com"}).AssertRedirectContains(path)
	sent = tests.FakeAWS(client).Sent()
	if len(sent) != 2 || sent[1].From != "news@acme.io" || sent[1].To[0] != "stranger@example.com" ||
		sent[1].Subject != "[Test] Custom subject" {
		t.Errorf("second test = %+v", sent)
	}

	relayed := models.Campaign{
		WorkspaceID: s.workspace.ID, Name: "Relayed", RelayKey: new("relay-test"), FromAddress: "news@acme.io",
		Status: models.CampaignSending,
	}
	check(model.Create(ctx, &relayed))
	owner.PostJSON(campaignPath(&s.workspace, &relayed)+"/test-sends", map[string]any{"email": "ana@example.com"}).
		AssertInvalid("campaign")
}

func TestTheRecipientLedgerFiltersAndSearchesRecipients(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	owner := client.ActingAs(&s.owner)

	for _, email := range []string{"gil+reject@example.com", "hal@example.com", "ivy@example.com", "jane@example.com"} {
		join(client, &s.list, email)
	}
	ana := must(model.Query[models.Contact]().WhereEq("email", "ana@example.com").First(ctx))
	check(model.Update(ctx, &ana, db.Values{"name": "Ana Lima"}))
	fay := must(model.Query[models.Contact]().WhereEq("email", "fay@example.com").First(ctx))
	check(model.Update(ctx, &fay, db.Values{"name": "Fay Chen"}))

	launch := s.wizard()
	launch["launch"] = true
	launch["subject_test"] = map[string]any{"subjects": []string{"First", "Second"}, "hours": 4, "by": "opens"}
	owner.PostJSON(campaignsPath(&s.workspace), launch).AssertRedirectContains(campaignsPath(&s.workspace) + "/")
	campaign := must(model.Query[models.Campaign]().WhereEq("workspace_id", s.workspace.ID).First(ctx))

	hal := must(model.Query[models.Contact]().WhereEq("email", "hal@example.com").First(ctx))
	check(audience.Unsubscribe(ctx, &s.list, &hal, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true}))
	check(campaigns.Feed(ctx))
	campaign = reloadCampaign(client, &campaign)

	recipient := func(email string) models.CampaignRecipient {
		return must(model.Related[models.CampaignRecipient](&campaign, "recipients").WhereEq("email", email).First(ctx))
	}
	addEvent := func(recipient models.CampaignRecipient, kind models.EventType) {
		if recipient.MessageID == nil {
			t.Fatalf("%s has no message", recipient.Email)
		}
		check(model.Create(ctx, &models.EmailEvent{
			WorkspaceID: campaign.WorkspaceID, Region: campaign.Region, MessageID: recipient.MessageID,
			CampaignID: &campaign.ID, CampaignRecipientID: &recipient.ID, Stream: models.MarketingStream,
			EventType: kind, Recipient: recipient.Email, SesMessageID: "test-" + recipient.ID.String(),
			Payload: db.JSON[json.RawMessage]{V: json.RawMessage(`{}`)}, OccurredAt: date.Now(ctx), ReceivedAt: date.Now(ctx),
		}))
	}
	addEvent(recipient("ana@example.com"), models.ClickEvent)
	addEvent(recipient("fay@example.com"), models.OpenEvent)
	addEvent(recipient("ivy@example.com"), models.BounceEvent)
	jane := recipient("jane@example.com")
	check(model.Update(ctx, &jane, db.Values{"status": models.RecipientQueued}))

	path := campaignPath(&s.workspace, &campaign)
	page := owner.Get(path).AssertInertia("campaigns/Show").
		AssertProp("recipient_summary.all", 6).
		AssertProp("recipient_summary.opened", 1).
		AssertProp("recipient_summary.clicked", 1).
		AssertProp("recipient_summary.bounced", 1).
		AssertProp("recipient_summary.failed", 1).
		AssertProp("recipient_summary.skipped", 1).
		AssertProp("recipient_summary.queued", 1)
	if rows := page.Prop[[]any]("recipient_rows.data"); len(rows) != 6 {
		t.Errorf("recipient rows = %d; want 6", len(rows))
	}

	checkRow := func(query string, email string) {
		url := path + "?" + query
		res := owner.Get(url).AssertInertia("campaigns/Show")
		if got := res.Prop[string]("recipient_rows.data.0.email"); got != email {
			t.Errorf("%s first recipient = %q; want %q", query, got, email)
		}
		if rows := res.Prop[[]any]("recipient_rows.data"); len(rows) != 1 {
			t.Errorf("%s rows = %d; want 1", query, len(rows))
		}
	}
	checkRow("recipient_status=clicked", "ana@example.com")
	checkRow("recipient_status=opened", "fay@example.com")
	checkRow("recipient_status=bounced", "ivy@example.com")
	checkRow("recipient_status=failed", "gil+reject@example.com")
	checkRow("recipient_status=skipped", "hal@example.com")
	checkRow("recipient_status=queued", "jane@example.com")
	checkRow("recipient_q=lima", "ana@example.com")
	checkRow("recipient_q="+url.QueryEscape("Fay"), "fay@example.com")
	checkRow("recipient_q=gil", "gil+reject@example.com")

	clicked := owner.Get(path + "?recipient_status=clicked").AssertInertia("campaigns/Show")
	if clicked.Prop[string]("recipient_rows.data.0.name") != "Ana Lima" ||
		clicked.Prop[string]("recipient_rows.data.0.status") != "sent" ||
		clicked.Prop[string]("recipient_rows.data.0.engagement") != "clicked" ||
		clicked.Prop[string]("recipient_rows.data.0.contact_id") != ana.ID.String() ||
		clicked.Prop[string]("recipient_rows.data.0.variant_label") == "" {
		t.Errorf("clicked row = %+v", clicked.Prop[map[string]any]("recipient_rows.data.0"))
	}
	failed := owner.Get(path + "?recipient_status=failed").AssertInertia("campaigns/Show")
	if failed.Prop[*string]("recipient_rows.data.0.last_error") == nil {
		t.Error("failed row has no error")
	}
}

func TestTheRecipientLedgerPagesFiftyAtATime(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	for i := range 50 {
		join(client, &s.list, "reader"+string(rune('a'+i%26))+string(rune('a'+i/26))+"@example.com")
	}
	campaign := s.draft(client)
	check(actions.StartCampaign(ctx, &campaign, &s.sender))
	path := campaignPath(&s.workspace, &campaign)

	first := client.ActingAs(&s.owner).Get(path).AssertInertia("campaigns/Show")
	if rows := first.Prop[[]any]("recipient_rows.data"); len(rows) != 50 {
		t.Errorf("first page = %d rows; want 50", len(rows))
	}
	second := client.ActingAs(&s.owner).Get(path + "?page=2").AssertInertia("campaigns/Show")
	if rows := second.Prop[[]any]("recipient_rows.data"); len(rows) != 2 {
		t.Errorf("second page = %d rows; want 2", len(rows))
	}
}
