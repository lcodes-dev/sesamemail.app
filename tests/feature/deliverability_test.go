package feature_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/campaigns"
	"app/dns"
	"app/jobs"
	"app/models"
	"app/tests"
)

func setPolicy(client *laraveltest.Client, key models.PolicyKey, value any) {
	must(model.Query[models.PolicyParameter]().WhereEq("key", string(key)).Update(client.Context(), db.Values{"value": db.NewJSON(json.RawMessage(must(json.Marshal(value))))}))
}

func TestAUsedUpQuotaHoldsTheRegionInsteadOfFailingItsEmails(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+quota@example.com")

	check(campaigns.Feed(client.Context()))

	gil := recipientOf(client, &campaign, "gil+quota@example.com")
	if gil.Status != models.RecipientSending || gil.MessageID == nil {
		t.Fatalf("gil = %s %v", gil.Status, gil.LastError)
	}
	message := must(model.Find[models.Message](client.Context(), *gil.MessageID))
	if message.State != models.Queued {
		t.Errorf("message = %s %v", message.State, message.StateReason)
	}
	region := must(model.Find[models.ConnectionRegion](client.Context(), s.sender.ConnectionRegionID))
	if !region.Blocked(date.Now(client.Context())) || !region.SendingEnabled {
		t.Errorf("region = blocked until %v, sending %v", region.BlockedUntil, region.SendingEnabled)
	}

	// While blocked, the job waits without asking SES, and the campaign holds without pausing.
	calls := tests.FakeAWS(client).CallsTo("ses:SendEmail")
	queuetest.Attempt(t, client.Context(), jobs.SendMessage{MessageID: message.ID}).AssertReleased()
	if after := tests.FakeAWS(client).CallsTo("ses:SendEmail"); after != calls {
		t.Errorf("calls = %d, want %d", after, calls)
	}
	check(campaigns.Feed(client.Context()))
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignSending || campaign.HoldReason == nil || !strings.Contains(*campaign.HoldReason, "SES stopped") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.HoldReason)
	}
}

func TestSendingPausedByAWSPausesTheCampaign(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+paused@example.com")

	check(campaigns.Feed(client.Context()))
	check(campaigns.Feed(client.Context()))

	gil := recipientOf(client, &campaign, "gil+paused@example.com")
	if gil.Status == models.RecipientFailed {
		t.Errorf("gil = %s %v", gil.Status, gil.LastError)
	}
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignPaused || campaign.PauseReason == nil || !strings.Contains(*campaign.PauseReason, "turned off by AWS") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.PauseReason)
	}
}

func TestSendsCountTowardTheQuotaBetweenRefreshes(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	must(model.Query[models.ConnectionRegion]().WhereEq("id", s.region.ID).Update(client.Context(), db.Values{"max_24h": 2.0}))
	as := client.WithToken(s.key)

	as.PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
	as.PostJSON("/v1/send", email("b@example.com")).AssertAccepted()
	as.PostJSON("/v1/send", email("c@example.com")).AssertTooManyRequests().AssertJSONPath("error.code", "quota")
}

func TestANewSenderWarmsUp(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	setPolicy(client, models.PolicyWarmupPaces, map[string]any{"moderate": map[string]any{"start": 1, "growth": 1.5, "every": 1}})
	campaign := s.sending(client)
	client.Freeze()
	fake := tests.FakeAWS(client)

	check(campaigns.Feed(client.Context()))
	client.Travel(time.Minute)
	check(campaigns.Feed(client.Context()))

	if len(fake.Sent()) != 1 {
		t.Fatalf("sent = %d, want 1", len(fake.Sent()))
	}
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignSending || campaign.HoldReason == nil || !strings.Contains(*campaign.HoldReason, "at today’s warm-up limit of 1 (1 left)") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.HoldReason)
	}

	client.Travel(24 * time.Hour)
	check(campaigns.Feed(client.Context()))
	if len(fake.Sent()) != 2 {
		t.Errorf("sent = %d, want 2", len(fake.Sent()))
	}
	if campaign = reloadCampaign(client, &campaign); campaign.Status != models.CampaignCompleted || campaign.HoldReason != nil {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.HoldReason)
	}
}

func TestACampaignWhoseEmailsBounceStopsItself(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	setPolicy(client, models.PolicyCampaignStopMinSent, 2)
	campaign := s.sending(client, "gil@example.com")
	must(model.Query[models.Campaign]().WhereEq("id", campaign.ID).Update(client.Context(), db.Values{"sent": 2}))
	now := date.Now(client.Context())
	check(model.Create(client.Context(), &models.EmailEvent{
		WorkspaceID:  s.workspace.ID,
		Region:       s.sender.Region,
		CampaignID:   &campaign.ID,
		Stream:       models.MarketingStream,
		EventType:    models.BounceEvent,
		Subtype:      new("Permanent"),
		Recipient:    "old@example.com",
		SesMessageID: "ses-1",
		Payload:      db.JSON[json.RawMessage]{V: json.RawMessage(`{}`)},
		OccurredAt:   now,
		ReceivedAt:   now,
	}))

	check(campaigns.Feed(client.Context()))

	if sent := tests.FakeAWS(client).Sent(); len(sent) != 0 {
		t.Errorf("sent = %d", len(sent))
	}
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignPaused || campaign.PauseReason == nil || !strings.Contains(*campaign.PauseReason, "50% of this campaign's emails bounced") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.PauseReason)
	}

	// Resuming is the person's call: the campaign doesn't stop itself again for the same bounces.
	if reason := must(actions.ResumeCampaign(client.Context(), &campaign, &s.owner, false)); reason != "" {
		t.Fatalf("resume = %s", reason)
	}
	check(campaigns.Feed(client.Context()))
	if sent := tests.FakeAWS(client).Sent(); len(sent) != 3 {
		t.Errorf("sent = %d, want 3", len(sent))
	}
}

func TestACampaignNeedsDMARCOnItsDomain(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	region := must(model.Find[models.ConnectionRegion](client.Context(), s.sender.ConnectionRegionID))
	other := tests.Identity(client, &region, models.DomainIdentity, "news.bare.io")
	check(model.Update(client.Context(), &other, db.Values{"status": models.IdentityVerified}))
	campaign := s.draft(client)
	check(model.Update(client.Context(), &campaign, db.Values{"from_address": "hi@news.bare.io"}))

	err := actions.LaunchDraft(client.Context(), &campaign, &s.owner, false)

	if err == nil || !strings.Contains(err.Error(), "_dmarc.bare.io") {
		t.Errorf("err = %v", err)
	}
	tests.FakeAWS(client).Publish(dns.TXT, "_dmarc.bare.io", "v=DMARC1; p=reject")
	check(actions.LaunchDraft(client.Context(), &campaign, &s.owner, false))
}

func TestACampaignFromALoneAddressNeedsItsDomainVerified(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	region := must(model.Find[models.ConnectionRegion](client.Context(), s.sender.ConnectionRegionID))
	address := tests.Identity(client, &region, models.EmailIdentity, "me@gmail.example")
	check(model.Update(client.Context(), &address, db.Values{"status": models.IdentityVerified}))
	tests.FakeAWS(client).Publish(dns.TXT, "_dmarc.gmail.example", "v=DMARC1; p=none")
	campaign := s.draft(client)
	check(model.Update(client.Context(), &campaign, db.Values{"from_address": "me@gmail.example"}))

	err := actions.LaunchDraft(client.Context(), &campaign, &s.owner, false)

	if err == nil || !strings.Contains(err.Error(), "Verify gmail.example as a domain") {
		t.Errorf("err = %v", err)
	}
}

// pastCampaigns records that the contact got n earlier campaigns in the last month.
func pastCampaigns(client *laraveltest.Client, s *campaignSetup, contact models.Contact, n int) {
	sentAt := date.Now(client.Context()).AddDate(0, 0, -30)
	for range n {
		past := s.draft(client)
		check(model.Create(client.Context(), &models.CampaignRecipient{
			CampaignID: past.ID, WorkspaceID: s.workspace.ID, ContactID: &contact.ID, Email: contact.Email,
			Status: models.RecipientSent, SentAt: &sentAt,
		}))
		check(models.MarkCampaignSent(client.Context(), s.workspace.ID, contact.ID, sentAt))
	}
	check(model.Update(client.Context(), &contact, db.Values{"created_at": sentAt.AddDate(0, -6, 0)}))
}

func TestPeopleWhoStoppedEngagingAreSkipped(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ana, fay := contactNamed(client, &s.workspace, "ana@example.com"), contactNamed(client, &s.workspace, "fay@example.com")
	pastCampaigns(client, &s, ana, 5)
	pastCampaigns(client, &s, fay, 5)
	check(models.MarkEngaged(client.Context(), s.workspace.ID, fay.ID, models.EngagedClick, date.Now(client.Context()).AddDate(0, 0, -10)))

	campaign := s.sending(client)

	ana2 := recipientOf(client, &campaign, "ana@example.com")
	if ana2.Status != models.RecipientSkipped || ana2.LastError == nil || *ana2.LastError != "not engaged lately" {
		t.Errorf("ana = %s %v", ana2.Status, ana2.LastError)
	}
	if status := recipientOf(client, &campaign, "fay@example.com").Status; status != models.RecipientQueued {
		t.Errorf("fay = %s", status)
	}

	everyone := s.draft(client)
	check(model.Update(client.Context(), &everyone, db.Values{"skip_unengaged": false}))
	check(actions.StartCampaign(client.Context(), &everyone, &s.sender))
	if status := recipientOf(client, &everyone, "ana@example.com").Status; status != models.RecipientQueued {
		t.Errorf("ana with skipping off = %s", status)
	}
}

func TestAnOpenMarksTheContactEngaged(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	s.sending(client, "gil+open@example.com")
	check(campaigns.Feed(client.Context()))

	deliverEvents(client)

	gil := contactNamed(client, &s.workspace, "gil+open@example.com")
	client.AssertDatabaseHas("contact_engagement", db.Values{"contact_id": gil.ID, "sends_since_engaged": 0})
	ana := contactNamed(client, &s.workspace, "ana@example.com")
	client.AssertDatabaseHas("contact_engagement", db.Values{"contact_id": ana.ID, "sends_since_engaged": 1, "last_engaged_at": nil})
}

func TestEachProviderIsSpreadThroughTheSend(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "ivy@example.com", "jon@example.com", "kim@gmail.com")

	order := must(model.Related[models.CampaignRecipient](&campaign, "recipients").OrderBy("next_attempt_at").Pluck[string](client.Context(), "email"))

	if len(order) != 5 || order[2] != "kim@gmail.com" {
		t.Errorf("order = %v", order)
	}
}
