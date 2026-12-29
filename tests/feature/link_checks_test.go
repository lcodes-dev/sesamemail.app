package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/actions"
	"app/campaigns"
	"app/links"
	"app/models"
	"app/notifications"
	"app/tests"
)

// linking makes the setup's email one with the links, approved like any other.
func (s *campaignSetup) linking(client *laraveltest.Client, hrefs ...string) {
	template := must(model.Find[models.Template](client.Context(), s.version.TemplateID))
	html := `<a href="{{ unsubscribe_url }}">Leave</a>`
	for _, href := range hrefs {
		html += `<a href="` + href + `">Read</a>`
	}
	s.version = must(actions.SaveVersion(client.Context(), &template, actions.Draft{Subject: "Spring is here", HTML: html}, actions.Author{}))
	check(actions.Approve(client.Context(), &template, &s.version, &s.owner))
	check(actions.CheckLinks{VersionID: s.version.ID}.Handle(client.Context()))
}

func TestApprovingAnEmailChecksItsLinks(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	httpclienttest.New(client).
		Respond("https://acme.io/moved", httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://elsewhere.com/")).
		Respond("https://acme.io/gone", httpclienttest.Status(http.StatusNotFound)).
		Respond("https://linkedin.com/*", httpclienttest.Status(999))

	s.linking(client, "https://acme.io/ok", "https://acme.io/moved", "https://acme.io/gone", "https://linkedin.com/in/a", "http://acme.io/plain")

	found := must(model.Query[models.LinkCheck]().WhereEq("template_version_id", s.version.ID).First(client.Context()))
	verdicts := []links.Verdict{}
	for _, result := range found.Results.V {
		verdicts = append(verdicts, result.Verdict)
	}
	want := []links.Verdict{links.Fine, links.Warning, links.Broken, links.Unsure, links.Warning}
	if len(verdicts) != len(want) || found.Broken != 1 || found.Warnings != 2 {
		t.Fatalf("results = %+v", found.Results.V)
	}
	for i := range want {
		if verdicts[i] != want[i] {
			t.Errorf("%s is %s (%s), want %s", found.Results.V[i].URL, verdicts[i], found.Results.V[i].Reason, want[i])
		}
	}
}

func TestABrokenLinkStopsALaunchUntilSomeoneSendsAnyway(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	httpclienttest.New(client).Respond("https://acme.io/gone", httpclienttest.Status(http.StatusNotFound))
	s.linking(client, "https://acme.io/gone")
	launch := s.wizard()
	launch["launch"] = true

	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), launch).AssertInvalid("links")
	client.AssertDatabaseCount("campaigns", 0)

	launch["send_anyway"] = true
	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), launch)
	campaign := must(model.Query[models.Campaign]().First(client.Context()))
	if campaign.Status != models.CampaignSending {
		t.Errorf("campaign = %s", campaign.Status)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "campaign.broken_links_accepted"})
}

func TestALinkThatBreaksBeforeAScheduledSendIsReportedAndHoldsIt(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	told := notificationtest.New(client)
	answers := httpclienttest.NewSequence(httpclienttest.Status(200)).WhenEmpty(httpclienttest.Status(500))
	httpclienttest.New(client).Respond("https://acme.io/sale", answers)
	s.linking(client, "https://acme.io/sale")
	campaign := s.draft(client)
	soon := date.Now(client.Context()).Add(30 * time.Minute)
	check(model.Update(client.Context(), &campaign, db.Values{"status": models.CampaignScheduled, "scheduled_at": soon}))

	check(actions.RecheckLinks{CampaignID: campaign.ID}.Handle(client.Context()))

	told.AssertSentTo(&s.owner, func(notice notificationtest.Sent[notifications.Notice]) bool {
		return strings.Contains(notice.Notification.Subject, "stopped working")
	})
	check(model.Update(client.Context(), &campaign, db.Values{"scheduled_at": date.Now(client.Context()).Add(-time.Second)}))
	check(actions.LaunchDueCampaigns(client.Context()))
	campaign = reloadCampaign(client, &campaign)
	if campaign.Status != models.CampaignPaused || !strings.Contains(*campaign.PauseReason, "https://acme.io/sale") {
		t.Fatalf("campaign = %s", campaign.Status)
	}
	client.ActingAs(&s.owner).DeleteJSON(campaignPath(&s.workspace, &campaign)+"/pause", map[string]any{"send_anyway": true})
	if campaign = reloadCampaign(client, &campaign); campaign.StartedAt == nil {
		t.Errorf("campaign = %s", campaign.Status)
	}
}

func TestACampaignsLinksCarryItsTags(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	httpclienttest.New(client)
	s.linking(client, "https://acme.io/sale", "https://other.com")
	launch := s.wizard()
	launch["launch"] = true
	launch["link_tags"] = map[string]any{"mode": "missing", "source": "newsletter", "medium": "email"}
	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), launch).AssertRedirectContains("/campaigns/")

	check(campaigns.Feed(client.Context()))

	html := *tests.FakeAWS(client).Sent()[0].HTML
	if !strings.Contains(html, "https://acme.io/sale?utm_source=newsletter&amp;utm_medium=email&amp;utm_campaign=spring-sale") || strings.Contains(html, "other.com?") {
		t.Errorf("html = %s", html)
	}
}

func TestInvalidCampaignLinkTagsAreRejected(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	sheet := s.wizard()
	sheet["link_tags"] = map[string]any{"mode": "bogus"}

	client.ActingAs(&s.owner).PostJSON(campaignsPath(&s.workspace), sheet).AssertInvalid("link_tags")
	client.AssertDatabaseCount("campaigns", 0)
}
