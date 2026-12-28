package feature_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/campaigns"
	"app/models"
	"app/ses/ingest"
	"app/tests"
)

func paces(client *laraveltest.Client, moderate, aggressive int) {
	pace := func(start int) map[string]any { return map[string]any{"start": start, "growth": 1.5, "every": 1} }
	setPolicy(client, models.PolicyWarmupPaces, map[string]any{"moderate": pace(moderate), "aggressive": pace(aggressive), "conservative": pace(1)})
}

func people(provider string, n int) []string {
	emails := make([]string, n)
	for i := range emails {
		emails[i] = fmt.Sprintf("p%d@%s", i, provider)
	}

	return emails
}

func sentTo(client *laraveltest.Client, campaign *models.Campaign, provider models.Provider) int {
	return int(must(model.Related[models.CampaignRecipient](campaign, "recipients").WhereEq("provider", provider).WhereNotNull("message_id").Count(client.Context())))
}

func standing(client *laraveltest.Client, s *campaignSetup, provider models.Provider) models.SenderProvider {
	return must(models.StandingWith(client.Context(), s.sender.ID, provider))
}

// eventsAt stores n events of a kind for the campaign at Gmail.
func eventsAt(client *laraveltest.Client, campaign *models.Campaign, kind models.EventType, n int, refusal *models.Refusal) {
	for i := range n {
		check(model.Create(client.Context(), &models.EmailEvent{
			WorkspaceID: campaign.WorkspaceID, Region: campaign.Region, CampaignID: &campaign.ID, Stream: models.MarketingStream,
			EventType: kind, Subtype: new("Permanent"), Recipient: fmt.Sprintf("p%d@gmail.com", i), SesMessageID: fmt.Sprintf("m%d", i),
			Provider: new(models.Google), Refusal: refusal, Payload: db.JSON[json.RawMessage]{V: json.RawMessage(`{}`)},
			OccurredAt: date.Now(client.Context()), ReceivedAt: date.Now(client.Context()),
		}))
	}
}

func TestAProviderAtItsLimitDoesNotHoldTheOthers(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	paces(client, 2, 100)
	campaign := s.sending(client, append(people("gmail.com", 5), "a@outlook.com", "b@outlook.com")...)

	feedAll(client, &campaign)

	if google, microsoft := sentTo(client, &campaign, models.Google), sentTo(client, &campaign, models.Microsoft); google != 2 || microsoft != 2 {
		t.Errorf("Gmail got %d and Microsoft %d, want 2 each", google, microsoft)
	}
}

func TestPacesNeverAddUp(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	paces(client, 2, 4)
	slow := s.sending(client, people("gmail.com", 8)...)
	check(model.Update(client.Context(), &slow, db.Values{"pace": models.ConservativePace}))
	fast := s.draft(client)
	client.ActingAs(&s.owner).PostJSON(campaignPath(&s.workspace, &fast)+"/launches", map[string]any{})
	fast = reloadCampaign(client, &fast)
	check(model.Update(client.Context(), &fast, db.Values{"pace": models.AggressivePace}))

	feedAll(client, &slow)
	feedAll(client, &fast)

	if a, b := sentTo(client, &slow, models.Google), sentTo(client, &fast, models.Google); a != 1 || b != 3 {
		t.Errorf("the slow campaign sent %d and the fast one %d, want 1 and 3", a, b)
	}
	day := must(models.SenderDaysOf(client.Context(), s.sender.ID))[models.Google][0]
	if day.Sent != 4 || day.OverCap != 2 {
		t.Errorf("sent %d, %d over the sender's own limit", day.Sent, day.OverCap)
	}
}

func TestDelaysHalveTheSpeedAndABlockStopsIt(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.sending(client, people("gmail.com", 3)...)
	eventsAt(client, &campaign, models.SendEvent, 60, nil)
	eventsAt(client, &campaign, models.DeliveryDelayEvent, 6, nil)

	check(campaigns.Feed(client.Context()))
	if rate := standing(client, &s, models.Google).Rate; rate != 0.5 {
		t.Errorf("rate = %v, want 0.5", rate)
	}

	eventsAt(client, &campaign, models.BounceEvent, 5, new(models.RefusedIP))
	client.Travel(2 * time.Minute)
	check(campaigns.CheckSender{IdentityID: s.sender.ID}.Handle(client.Context()))
	if now := standing(client, &s, models.Google); now.Health != models.Blocked || *now.Stage != models.StageProbing || now.StageCap != 20 {
		t.Errorf("standing = %+v", now)
	}

	// Two clean days: the probes get through, then the readers' days start.
	client.Travel(24 * time.Hour)
	eventsAt(client, &campaign, models.SendEvent, 20, nil)
	client.Travel(24 * time.Hour)
	check(campaigns.AdvanceRecoveries(client.Context()))
	if now := standing(client, &s, models.Google); now.Health != models.Healthy || *now.Stage != models.StageReaders || now.StageCap != 100 {
		t.Errorf("standing = %+v", now)
	}
}

func TestComplaintsPauseOnlyTheirProvider(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	setPolicy(client, models.PolicyPacingPauseMinSent, 10)
	setPolicy(client, models.PolicyCampaignStopMinSent, 100000)
	campaign := s.sending(client, append(people("gmail.com", 3), "a@outlook.com")...)
	check(model.Update(client.Context(), &campaign, db.Values{"sent": 20}))
	eventsAt(client, &campaign, models.SendEvent, 20, nil)
	eventsAt(client, &campaign, models.ComplaintEvent, 3, nil)

	feedAll(client, &campaign)

	if google, microsoft := sentTo(client, &campaign, models.Google), sentTo(client, &campaign, models.Microsoft); google != 0 || microsoft != 1 {
		t.Errorf("Gmail got %d and Microsoft %d, want 0 and 1", google, microsoft)
	}
	if !must(campaigns.ResumeProvider(client.Context(), &campaign, models.Google)) {
		t.Fatal("nothing to resume")
	}
	client.Travel(2 * time.Minute)
	feedAll(client, &campaign)
	if google := sentTo(client, &campaign, models.Google); google != 3 {
		t.Errorf("Gmail got %d after resuming, want 3", google)
	}
}

func TestRecoveryReachesReadersFirst(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	check(campaigns.StartRecovery(client.Context(), &s.sender, models.Google, &s.owner, true))
	campaign := s.sending(client, people("gmail.com", 4)...)
	reader := recipientOf(client, &campaign, "p1@gmail.com")
	check(model.Update(client.Context(), &reader, db.Values{"tier": models.TierA}))

	feedAll(client, &campaign)

	if google := sentTo(client, &campaign, models.Google); google != 1 {
		t.Errorf("Gmail got %d, want only the reader", google)
	}
	if status := recipientOf(client, &campaign, "p2@gmail.com").Status; status != models.RecipientSkipped {
		t.Errorf("someone who doesn't read is %s, want skipped", status)
	}
}

func TestABlockNeverSuppressesTheContact(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)
	blocked := bounce(*region.ConfigSet)
	blocked["bounce"].(map[string]any)["bouncedRecipients"] = []any{map[string]any{
		"emailAddress": "gone@example.com", "diagnosticCode": "550 5.7.1 messages weren't sent, part of their network is on our block list (S3150)",
	}}
	check(ingest.Ingest(client.Context(), &region, notification(topic, blocked)))

	event := storedEvents(client, &s.workspace)[0]
	if event.Refusal == nil || *event.Refusal != models.RefusedIP {
		t.Errorf("refusal = %v", event.Refusal)
	}
	suppressions := model.Related[models.Suppression](&s.workspace, "suppressions")
	if count := must(suppressions.Count(client.Context())); count != 0 {
		t.Errorf("%d suppressed", count)
	}

	// One that an older version suppressed for the same reason is given back.
	check(models.Suppress(client.Context(), s.workspace.ID, "gone@example.com", models.Bounced, "ses", models.Origin{EmailEventID: &event.ID}))
	check(ingest.RestoreBlocked(client.Context()))
	if count := must(suppressions.Count(client.Context())); count != 0 {
		t.Errorf("%d still suppressed", count)
	}
	if calls := tests.FakeAWS(client).CallsTo("ses:DeleteSuppressedDestination"); calls != 1 {
		t.Errorf("%d calls to lift it in SES", calls)
	}
}

func TestEstimatesPlayTheWarmupForward(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	pace := models.Pace{Start: 100, Growth: 1.5, Every: 1}

	short := must(campaigns.EstimateDelivery(ctx, &s.sender, pace, map[models.Provider]int{models.Google: 80}, date.Now(ctx), 10))
	long := must(campaigns.EstimateDelivery(ctx, &s.sender, pace, map[models.Provider]int{models.Google: 400, models.Yahoo: 50}, date.Now(ctx), 10))

	if short.Days != 1 || long.Days != 3 || *long.Reached[1].DoneBy != models.Today(ctx) || *long.Reached[0].DoneBy != models.Today(ctx).AddDays(2) {
		t.Errorf("days = %d and %d, reached %v", short.Days, long.Days, long.Reached)
	}
	conservative := models.Pace{Start: 100, Growth: 1.5, Every: 2}
	if days := must(campaigns.EstimateDelivery(ctx, &s.sender, conservative, map[models.Provider]int{models.Google: 400}, date.Now(ctx), 10)).Days; days != 4 {
		t.Errorf("a slow pace takes %d days, want 4", days)
	}
	own := models.Pace{Start: 100, Growth: 1.5, Every: 1, Starts: map[models.Provider]int{models.Google: 400}}
	reached := must(campaigns.EstimateDelivery(ctx, &s.sender, own, map[models.Provider]int{models.Google: 400, models.Yahoo: 300}, date.Now(ctx), 10)).Reached
	if reached[0].FirstDay != 400 || *reached[0].DoneBy != models.Today(ctx) || reached[1].FirstDay != 100 || *reached[1].DoneBy != models.Today(ctx).AddDays(2) {
		t.Errorf("reached = %v, want Google to start with its own number", reached)
	}
}
