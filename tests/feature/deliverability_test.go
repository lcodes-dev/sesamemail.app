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

	"app/audience"
	"app/jobs"
	"app/models"
	"app/tests"
)

func setPolicy(client *laraveltest.Client, key string, value any) {
	must(model.Query[models.PolicyParameter]().WhereEq("key", key).Update(client.Context(), db.Values{"value": db.NewJSON(value)}))
}

func TestAUsedUpQuotaHoldsTheRegionInsteadOfFailingItsEmails(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+quota@example.com")

	check(audience.Feed(client.Context()))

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
	check(audience.Feed(client.Context()))
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignSending || campaign.HoldReason == nil || !strings.Contains(*campaign.HoldReason, "SES stopped") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.HoldReason)
	}
}

func TestSendingPausedByAWSPausesTheCampaign(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, "gil+paused@example.com")

	check(audience.Feed(client.Context()))
	check(audience.Feed(client.Context()))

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
	setPolicy(client, "warmup.first_day", 1)
	campaign := s.sending(client)
	client.Freeze()
	fake := tests.FakeAWS(client)

	check(audience.Feed(client.Context()))
	client.Travel(time.Minute)
	check(audience.Feed(client.Context()))

	if len(fake.Sent()) != 1 {
		t.Fatalf("sent = %d, want 1", len(fake.Sent()))
	}
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignSending || campaign.HoldReason == nil || !strings.Contains(*campaign.HoldReason, "Warming up acme.io") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.HoldReason)
	}

	client.Travel(24 * time.Hour)
	check(audience.Feed(client.Context()))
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
	setPolicy(client, "campaign.stop_min_sent", 2)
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

	check(audience.Feed(client.Context()))

	if sent := tests.FakeAWS(client).Sent(); len(sent) != 0 {
		t.Errorf("sent = %d", len(sent))
	}
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignPaused || campaign.PauseReason == nil || !strings.Contains(*campaign.PauseReason, "50% of this campaign's emails bounced") {
		t.Errorf("campaign = %s %v", campaign.Status, campaign.PauseReason)
	}
}
