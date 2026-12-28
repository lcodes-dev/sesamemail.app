package feature_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/campaigns"
	"app/models"
	"app/tests"
)

// comparing launches a campaign to n people that compares two subject lines on half of them.
func comparing(client *laraveltest.Client, s *campaignSetup, n int) models.Campaign {
	for i := range n - 2 {
		join(client, &s.list, fmt.Sprintf("p%d@example.com", i))
	}
	launch := s.wizard()
	launch["launch"] = true
	launch["subject_test"] = map[string]any{"subjects": []string{"Spring is here", "Your spring deal"}, "share": 50, "hours": 4}
	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), launch).AssertRedirectContains("/campaigns/")

	return must(model.Query[models.Campaign]().First(client.Context()))
}

func feedAll(client *laraveltest.Client, campaign *models.Campaign) {
	for range 30 {
		check(model.Update(client.Context(), campaign, db.Values{"fed_until": nil}))
		check(campaigns.Feed(client.Context()))
		*campaign = reloadCampaign(client, campaign)
	}
}

func opens(client *laraveltest.Client, campaign *models.Campaign, variant models.VariantResult, n int) {
	recipients := must(model.Related[models.CampaignRecipient](campaign, "recipients").WhereEq("variant_id", variant.ID).Limit(n).Get(client.Context()))
	for _, recipient := range recipients {
		check(model.Create(client.Context(), &models.EmailEvent{
			WorkspaceID: campaign.WorkspaceID, Region: campaign.Region, CampaignID: &campaign.ID, CampaignRecipientID: &recipient.ID,
			Stream: models.MarketingStream, EventType: models.OpenEvent, Recipient: recipient.Email, SesMessageID: "x",
			Payload: db.JSON[json.RawMessage]{V: json.RawMessage(`{}`)}, OccurredAt: date.Now(client.Context()), ReceivedAt: date.Now(client.Context()),
		}))
	}
}

func TestTheBestSubjectGoesToEveryoneElse(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := comparing(client, &s, 40)

	feedAll(client, &campaign)

	results := must(models.VariantResultsOf(client.Context(), campaign.ID))
	if results[0].Sent != 10 || results[1].Sent != 10 || campaign.Sent != 20 || campaign.Status != models.CampaignSending {
		t.Fatalf("while testing: %+v, %d sent, %s", results, campaign.Sent, campaign.Status)
	}
	opens(client, &campaign, results[1], 9)
	opens(client, &campaign, results[0], 2)
	client.Travel(5 * time.Hour)
	check(actions.PickWinner{CampaignID: campaign.ID}.Handle(client.Context()))
	campaign = reloadCampaign(client, &campaign)
	feedAll(client, &campaign)

	if *campaign.WinnerVariantID != results[1].ID || campaign.Sent != 40 || campaign.Status != models.CampaignCompleted {
		t.Errorf("in the end: %d sent, %s", campaign.Sent, campaign.Status)
	}
	second := 0
	for _, email := range tests.FakeAWS(client).Sent() {
		if email.Subject == "Your spring deal" {
			second++
		}
	}
	if second != 30 {
		t.Errorf("%d got the winner, want 30", second)
	}
}

func TestWithoutAClearLeadTheFirstSubjectWins(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := comparing(client, &s, 40)
	feedAll(client, &campaign)
	results := must(models.VariantResultsOf(client.Context(), campaign.ID))
	opens(client, &campaign, results[1], 5)
	opens(client, &campaign, results[0], 4)
	client.Travel(5 * time.Hour)

	check(actions.PickWinner{CampaignID: campaign.ID}.Handle(client.Context()))

	if campaign = reloadCampaign(client, &campaign); *campaign.WinnerVariantID != results[0].ID {
		t.Error("a lead that could be luck won")
	}
}

func TestAPersonCanPickTheWinnerEarly(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := comparing(client, &s, 20)
	results := must(models.VariantResultsOf(client.Context(), campaign.ID))
	pick := campaignPath(&s.workspace, &campaign) + "/winners"

	client.ActingAs(&s.owner).PostJSON(pick, map[string]any{"variant_id": results[1].ID})
	client.ActingAs(&s.owner).PostJSON(pick, map[string]any{"variant_id": results[0].ID}).AssertInvalid("campaign")

	campaign = reloadCampaign(client, &campaign)
	feedAll(client, &campaign)
	if *campaign.WinnerVariantID != results[1].ID || campaign.Sent != 20 {
		t.Errorf("winner = %s, %d sent", campaign.WinnerVariantID, campaign.Sent)
	}
}

func TestASmallAudienceIsSplitWithoutAWinner(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	launch := s.wizard()
	launch["launch"] = true
	launch["subject_test"] = map[string]any{"subjects": []string{"One"}}
	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), launch).AssertInvalid("subject_test")
	launch["subject_test"] = map[string]any{"subjects": []string{"One", "Two"}}
	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), launch)
	campaign := must(model.Query[models.Campaign]().First(client.Context()))

	feedAll(client, &campaign)

	subjects := []string{}
	for _, email := range tests.FakeAWS(client).Sent() {
		subjects = append(subjects, email.Subject)
	}
	if joined := strings.Join(subjects, " "); campaign.Status != models.CampaignCompleted || !strings.Contains(joined, "One") || !strings.Contains(joined, "Two") {
		t.Errorf("%s, subjects %q", campaign.Status, joined)
	}
}
