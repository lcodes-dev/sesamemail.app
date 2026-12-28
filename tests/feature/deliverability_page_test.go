package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/campaigns"
	"app/models"
	"app/notifications"
	"app/postmaster"
	"app/services"
	"app/tests"
)

func deliverabilityPath(s *campaignSetup) string { return "/w/" + s.workspace.Slug + "/deliverability" }

func TestReadinessListsWhatADomainStillNeeds(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)

	checks := func() []string {
		problems := []string{}
		page := client.ActingAs(&s.owner).Get(deliverabilityPath(&s)).AssertInertia("deliverability/Show").LoadDeferredProps()
		for _, check := range page.Prop[[]struct {
			Checks []struct {
				Name  string `json:"name"`
				State string `json:"state"`
			} `json:"checks"`
		}]("readiness")[0].Checks {
			if check.State != "ok" {
				problems = append(problems, check.Name+" "+check.State)
			}
		}
		return problems
	}

	if problems := checks(); !slices.Contains(problems, "DMARC warn") {
		t.Errorf("problems = %v, want DMARC to miss its reports", problems)
	}
}

func TestDeliverabilityMonitoringFiltersByWindowAndProvider(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)

	client.ActingAs(&s.owner).Get(deliverabilityPath(&s)+"?days=7&provider=google").
		AssertInertia("deliverability/Show").
		AssertProp("look", map[string]any{"days": float64(7), "provider": "google"})

	client.ActingAs(&s.owner).Get(deliverabilityPath(&s)+"?days=999&provider=bogus").
		AssertInertia("deliverability/Show").
		AssertProp("look", map[string]any{"days": float64(30), "provider": ""})
}

func TestASendersPaceCanBeChangedFromEitherPage(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	pace := func() string { return string(*must(model.Find[models.Identity](client.Context(), s.sender.ID)).Pace) }

	client.ActingAs(&s.owner).PutJSON(deliverabilityPath(&s)+"/senders/"+s.sender.ID.String()+"/pace", map[string]any{"name": "conservative"}).AssertRedirectContains("")
	if pace() != "conservative" {
		t.Fatalf("pace = %s", pace())
	}
	campaign := s.draft(client)
	path := campaignPath(&s.workspace, &campaign) + "/pace"
	client.ActingAs(&s.owner).PutJSON(path, map[string]any{"name": "aggressive"})
	if own := reloadCampaign(client, &campaign).Pace; own == nil || *own != models.AggressivePace || pace() != "conservative" {
		t.Errorf("campaign's pace = %v and the sender's %s, want only the campaign's to change", own, pace())
	}
	client.ActingAs(&s.owner).PutJSON(path, map[string]any{"name": "custom", "custom": map[string]any{"start": 40, "growth": 2, "every": 1}})
	if own := reloadCampaign(client, &campaign).Pace; own != nil || pace() != "custom" {
		t.Errorf("campaign's pace = %v and the sender's %s, want custom on the sender alone", own, pace())
	}
	client.ActingAs(&s.owner).PutJSON(path, map[string]any{"name": "custom", "custom": map[string]any{"start": 0, "growth": 2, "every": 1}}).AssertStatus(422)
}

func TestTheFirstCampaignSetsItsSendersPace(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	paces(client, 10, 100)
	plan := map[string]any{"from_address": "news@acme.io", "people": map[string]int{"google": 40}}

	client.ActingAs(&s.owner).PostJSON("/w/"+s.workspace.Slug+"/campaign-estimates", plan).
		AssertJSONPath("pace", nil).AssertJSONPath("days", 3).AssertJSONPath("reached.0.first_day", 10)

	form := s.wizard()
	form["pace"] = map[string]any{"name": "aggressive"}
	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), form).AssertRedirectContains("")

	client.ActingAs(&s.owner).PostJSON("/w/"+s.workspace.Slug+"/campaign-estimates", plan).
		AssertJSONPath("pace", "aggressive").AssertJSONPath("days", 1)
}

func TestARecoveryStartsAndEndsFromThePage(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	path := deliverabilityPath(&s) + "/senders/" + s.sender.ID.String() + "/recoveries"

	client.ActingAs(&s.owner).PostJSON(path, map[string]any{"provider": "microsoft", "skip_held": true}).AssertRedirectContains("")
	if at := standing(client, &s, models.Microsoft); at.Stage == nil || *at.Stage != models.StageReaders || !at.SkipsHeld {
		t.Errorf("standing = %+v, want a recovery", at)
	}
	client.ActingAs(&s.owner).DeleteJSON(path+"/microsoft", nil).AssertRedirectContains("")
	if at := standing(client, &s, models.Microsoft); at.Stage != nil {
		t.Errorf("stage = %v, want none", *at.Stage)
	}
	client.ActingAs(&s.owner).DeleteJSON(path+"/nobody", nil).AssertStatus(404)
}

func TestDedicatedIPsCarryCampaignsOnly(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	aws := tests.FakeAWS(client)
	region := must(model.Find[models.ConnectionRegion](client.Context(), s.sender.ConnectionRegionID))
	path := deliverabilityPath(&s) + "/regions/" + region.ID.String()

	member := tests.MemberOf(client, &s.workspace, models.Member)
	client.ActingAs(&member).PostJSON(path+"/dedicated-ips", nil).AssertStatus(403)
	client.ActingAs(&s.owner).PostJSON(path+"/dedicated-ips", nil).AssertRedirectContains("")

	if pool := aws.DeliveryOf(region.Region, *region.MktgConfigSet).Pool; pool == "" || aws.DeliveryOf(region.Region, *region.ConfigSet).Pool != "" {
		t.Errorf("campaigns use pool %q, want one, and none for account email", pool)
	}
	client.ActingAs(&s.owner).Get(deliverabilityPath(&s)).AssertProp("regions.0.dedicated", true)
	client.ActingAs(&s.owner).PutJSON(path, map[string]any{"checks_addresses": true}).AssertRedirectContains("")
	if !aws.Validates(region.Region, *region.MktgConfigSet) {
		t.Error("SES doesn't check campaign addresses")
	}
	pool := aws.DeliveryOf(region.Region, *region.MktgConfigSet).Pool
	client.ActingAs(&s.owner).DeleteJSON(path+"/dedicated-ips", nil).AssertRedirectContains("")
	if aws.DeliveryOf(region.Region, *region.MktgConfigSet).Pool != "" || aws.HasPool(region.Region, pool) {
		t.Error("the pool is still there, and still costs money")
	}
}

// finished is a campaign that ended a day ago, with regular readers at Gmail and Outlook of whom some opened.
func finished(client *laraveltest.Client, s *campaignSetup, readers, atGmail, atOutlook int) models.Campaign {
	ctx := client.Context()
	campaign := s.draft(client)
	ended := date.Now(ctx).Add(-25 * time.Hour)
	check(model.Update(ctx, &campaign, db.Values{"status": models.CampaignCompleted, "completed_at": ended}))
	for provider, opened := range map[models.Provider]int{models.Google: atGmail, models.Microsoft: atOutlook} {
		_, err := db.Exec(ctx, `
			with people as (
				insert into contacts (id, workspace_id, email, status, created_at, updated_at)
				select gen_random_uuid(), ?, ? || n || '@example.com', 'active', ?, ? from generate_series(1, ?) n returning id, workspace_id, email
			)
			insert into campaign_recipients (id, campaign_id, workspace_id, contact_id, email, status, provider, tier, created_at, updated_at)
			select gen_random_uuid(), ?, workspace_id, id, email, 'sent', ?, 'A', ?, ? from people`,
			campaign.WorkspaceID, string(provider)+campaign.ID.String(), ended, ended, readers, campaign.ID, provider, ended, ended)
		check(err)
		_, err = db.Exec(ctx, `
			insert into email_events (id, workspace_id, region, campaign_id, campaign_recipient_id, stream, event_type, recipient, ses_message_id, payload, occurred_at, received_at)
			select gen_random_uuid(), workspace_id, 'eu-west-1', campaign_id, id, 'marketing', 'open', email, email, '{}', ?, ? from campaign_recipients
			where campaign_id = ? and provider = ? limit ?`, ended, ended, campaign.ID, provider, opened)
		check(err)
	}

	return campaign
}

func TestAProviderThatSuddenlyOpensLessIsNoticed(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	sent := notificationtest.New(client)
	judge := func(atGmail, atOutlook int) models.ProviderHealth {
		campaign := finished(client, &s, 400, atGmail, atOutlook)
		check(campaigns.JudgeProviders(client.Context()))
		verdict := must(db.Table("provider_results").WhereEq("campaign_id", campaign.ID).WhereEq("provider", models.Microsoft).Pluck[models.ProviderHealth](client.Context(), "verdict"))
		client.Travel(24 * time.Hour)

		return verdict[0]
	}

	for range 3 {
		if verdict := judge(160, 160); verdict != models.TooLittle {
			t.Errorf("verdict = %s, want to know the sender first", verdict)
		}
	}
	if verdict := judge(80, 80); verdict != models.Healthy {
		t.Errorf("verdict = %s after a weak subject line, want healthy", verdict)
	}
	if verdict := judge(160, 60); verdict != models.PossibleSpam {
		t.Errorf("verdict = %s, want possible spam", verdict)
	}
	if at := standing(client, &s, models.Microsoft); at.Health != models.Healthy {
		t.Errorf("health = %s, want nothing shown until the detector is trusted", at.Health)
	}
	setPolicy(client, models.PolicyShowSpamVerdicts, true)
	judge(160, 60)
	if at := standing(client, &s, models.Microsoft); at.Health != models.PossibleSpam {
		t.Errorf("health = %s, want possible spam", at.Health)
	}
	sent.AssertNothingSent()
}

func TestPostmasterWarnsBeforeGmailDoes(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	services.From(client.Context()).Sesame.GoogleClientID = "client"
	sent := notificationtest.New(client)
	yesterday := date.Now(client.Context()).AddDate(0, 0, -1)
	http := httpclienttest.New(client)
	http.Respond("oauth2.googleapis.com/token", httpclienttest.JSON(map[string]string{"access_token": "a", "refresh_token": "r"}))
	http.Respond("gmailpostmastertools.googleapis.com/v2/domains/acme.io/complianceStatus", httpclienttest.JSON(map[string]any{}))
	http.Respond("gmailpostmastertools.googleapis.com/v2/domains/acme.io/domainStats:query", httpclienttest.JSON(map[string]any{
		"domainStats": []any{map[string]any{
			"metric": "SPAM_RATE", "value": map[string]any{"doubleValue": 0.0012},
			"date": map[string]int{"year": yesterday.Year(), "month": int(yesterday.Month()), "day": yesterday.Day()},
		}},
	}))
	connection := models.PostmasterConnection{WorkspaceID: s.workspace.ID, RefreshToken: crypt.Encrypted[string]{Value: "r"}}
	check(model.Create(client.Context(), &connection))

	check(postmaster.PullAll(client.Context()))
	check(postmaster.PullAll(client.Context()))

	client.ActingAs(&s.owner).Get(deliverabilityPath(&s)).AssertProp("postmaster.domains.0.found", true).AssertProp("postmaster.days.0.spam_rate", 0.0012)
	sent.AssertSentTo[notifications.Notice](&s.owner)
	sent.AssertSentTimes[notifications.Notice](1)
}

func TestATestInTheSpamFolderShowsOnDeliverability(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	campaign := s.draft(client)
	path := campaignPath(&s.workspace, &campaign) + "/placements"

	client.ActingAs(&s.owner).PostJSON(path, map[string]any{"emails": []string{"me@gmail.com", "me@outlook.com"}}).AssertRedirectContains("")
	test := must(model.Query[models.PlacementTest]().WhereEq("campaign_id", campaign.ID).WhereEq("provider", models.Microsoft).First(client.Context()))
	client.ActingAs(&s.owner).PutJSON(path+"/"+test.ID.String(), map[string]any{"landed": "spam"}).AssertRedirectContains("")

	if microsoft, google := standing(client, &s, models.Microsoft), standing(client, &s, models.Google); microsoft.Health != models.LikelySpam || google.Health != models.Healthy {
		t.Errorf("Microsoft is %s and Gmail %s, want only Microsoft to file it as spam", microsoft.Health, google.Health)
	}
	if n := must(model.Related[models.Message](&s.workspace, "messages").Count(client.Context())); n != 2 {
		t.Errorf("%d tests sent, want 2", n)
	}
}
