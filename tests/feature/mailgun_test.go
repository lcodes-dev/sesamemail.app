package feature_test

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/campaigns"
	"app/mailgun"
	"app/models"
	"app/tests"
)

// ghostEmail is what Ghost sends for one batch of a newsletter.
func ghostEmail(to ...string) url.Values {
	variables := map[string]map[string]string{}
	for _, address := range to {
		name, _, _ := strings.Cut(address, "@")
		variables[address] = map[string]string{
			"name": name, "list_unsubscribe": "https://blog.example/leave/" + name, "message_id": "post-1." + name + "@acme.io",
		}
	}
	encoded := must(json.Marshal(variables))

	return url.Values{
		"to": to, "from": {`"Acme News" <news@acme.io>`}, "h:Reply-To": {"editor@acme.io"}, "subject": {"This week, %recipient.name%"},
		"html":                    {`<p>Hi %recipient.name%</p><a href="https://acme.io/post">Read</a>`},
		"text":                    {"Hi %recipient.name%"},
		"recipient-variables":     {string(encoded)},
		"h:Sender":                {"news@acme.io"},
		"h:Auto-Submitted":        {"auto-generated"},
		"h:List-Unsubscribe":      {"<%recipient.list_unsubscribe%>, <%tag_unsubscribe_email%>"},
		"h:List-Unsubscribe-Post": {"List-Unsubscribe=One-Click"},
		"h:Message-Id":            {"<%recipient.message_id%>"},
		"v:email-id":              {"post-1"},
		"o:tag":                   {"ghost-email", "bulk-email"},
		"o:tracking-opens":        {"true"},
	}
}

type mailgunPage struct {
	Items  []mailgun.Event   `json:"items"`
	Paging map[string]string `json:"paging"`
}

func asMailgun(client *laraveltest.Client, key string) *laraveltest.Client {
	return client.WithHeader("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("api:"+key)))
}

func headers(pairs [][2]string) map[string]string {
	found := map[string]string{}
	for _, pair := range pairs {
		found[pair[0]] = pair[1]
	}

	return found
}

func TestAGhostNewsletterBecomesOneCampaign(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	app := asMailgun(client, key)
	aws := tests.FakeAWS(client)

	app.Post("/v3/acme.io/messages", ghostEmail("ana@example.com", "eve@example.com")).AssertOK().
		AssertJSON(map[string]any{"id": "<%recipient.message_id%>", "message": "Queued. Thank you."})
	app.Post("/v3/acme.io/messages", ghostEmail("ana@example.com", "eve@example.com")).AssertOK()
	app.Post("/v3/acme.io/messages", ghostEmail("fay@example.com")).AssertOK()

	client.AssertDatabaseCount("campaigns", 1)
	campaign := must(model.Query[models.Campaign]().First(client.Context()))
	if campaign.Status != models.CampaignSending || campaign.Total != 3 || campaign.ListID != nil {
		t.Fatalf("campaign = %s %d %v", campaign.Status, campaign.Total, campaign.ListID)
	}

	for range 5 {
		check(campaigns.Feed(client.Context()))
		client.Travel(time.Second)
	}

	sent := aws.Sent()
	if len(sent) != 2 {
		t.Fatalf("sent %d emails", len(sent))
	}
	first := sent[0]
	carried := headers(first.Headers)
	if first.Subject != "This week, ana" || first.ReplyTo[0] != "editor@acme.io" || !strings.Contains(*first.HTML, "<p>Hi ana</p><a ses:no-track href=") {
		t.Errorf("email = %+v", first)
	}
	if carried["List-Unsubscribe"] != "<https://blog.example/leave/ana>" || carried["Message-Id"] != "" || carried["Sender"] != "" {
		t.Errorf("headers = %v", carried)
	}

	client.ActingAs(&s.owner).Get(campaignPath(&s.workspace, &campaign)).AssertProp("list", nil).AssertProp("version", nil)
	client.ActingAs(&s.owner).Get(campaignsPath(&s.workspace)).AssertProp("campaigns.0.list", nil)
}

func TestGhostReadsBackWhatHappened(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	app := asMailgun(client, key)
	check(models.Suppress(client.Context(), s.workspace.ID, "gone@example.com", models.Bounced, "test", models.Origin{}))
	app.Post("/v3/acme.io/messages", ghostEmail("ana@example.com", "fay@example.com", "gone@example.com")).AssertOK()
	for range 5 {
		check(campaigns.Feed(client.Context()))
		client.Travel(time.Second)
	}
	deliverEvents(client)
	client.Travel(24 * time.Hour)

	filter := url.Values{
		"event": {"delivered OR opened OR failed OR unsubscribed OR complained"}, "tags": {"bulk-email AND ghost-email"},
		"begin": {"1700000000.5"}, "ascending": {"yes"}, "limit": {"2"},
	}
	seen := map[string]mailgun.Event{}
	address := "/v3/acme.io/events"
	for range 5 {
		answer := app.Get(address + "?" + filter.Encode()).AssertOK().JSON[mailgunPage]()
		if len(answer.Items) == 0 {
			break
		}
		for _, event := range answer.Items {
			seen[event.Recipient+" "+event.Event] = event
		}
		address = "/v3/acme.io/events/" + answer.Paging["next"][strings.LastIndex(answer.Paging["next"], "/")+1:]
	}

	if len(seen) != 3 {
		t.Fatalf("events = %+v", seen)
	}
	delivered := seen["ana@example.com delivered"]
	if delivered.Message.Headers["message-id"] != "post-1.ana@acme.io" || delivered.UserVariables["email-id"] != "post-1" || delivered.Timestamp == 0 {
		t.Errorf("delivered = %+v", delivered)
	}
	if failed := seen["gone@example.com failed"]; failed.Severity != "permanent" || failed.DeliveryStatus.Code != 605 {
		t.Errorf("failed = %+v", failed)
	}
	filter.Set("tags", "another")
	if answer := app.Get("/v3/acme.io/events?" + filter.Encode()).JSON[mailgunPage](); len(answer.Items) != 0 {
		t.Errorf("another tag's events = %+v", answer.Items)
	}
}

func TestASingleMailgunEmailGoesRightOut(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	aws := tests.FakeAWS(client)
	app := asMailgun(client, s.key)

	id := app.Post("/v3/acme.io/messages", url.Values{
		"from": {"Acme <hello@acme.io>"}, "to": {"Ana <Ana@Example.com>, bo@example.com"}, "subject": {"Reset  your password"}, "html": {`<a href="https://acme.io">Reset</a>`},
		"v:user": {"7"},
	}).AssertOK().JSON[map[string]string]()["id"]

	client.AssertDatabaseCount("campaigns", 0)
	sent := aws.Sent()
	if len(sent) != 1 || strings.Join(sent[0].To, " ") != "ana@example.com bo@example.com" || *sent[0].HTML != `<a href="https://acme.io">Reset</a>` {
		t.Fatalf("sent = %+v", sent)
	}
	deliverEvents(client)
	client.Travel(time.Minute)
	events := app.Get("/v3/acme.io/events?event=delivered").AssertOK().JSON[mailgunPage]().Items
	if len(events) == 0 || "<"+events[0].Message.Headers["message-id"]+">" != id || events[0].UserVariables["user"] != "7" {
		t.Errorf("events = %+v, id = %s", events, id)
	}
}

func TestMailgunErrorsSayWhatToDo(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	app := asMailgun(client, key)

	for want, answer := range map[string]*webtest.Response{
		"doesn't know this API key": asMailgun(client, "key-123").Post("/v3/acme.io/messages", ghostEmail("ana@example.com")).AssertUnauthorized(),
		"isn't a verified domain":   app.Post("/v3/other.io/messages", ghostEmail("ana@example.com")).AssertNotFound(),
		"have this part":            app.Get("/v3/routes").AssertNotFound(),
		"Add a subject":             app.Post("/v3/acme.io/messages", url.Values{"from": {"a@acme.io"}, "to": {"b@c.io"}, "text": {"x"}}).AssertBadRequest(),
		"templates don't work":      app.Post("/v3/acme.io/messages", url.Values{"from": {"a@acme.io"}, "to": {"b@c.io"}, "template": {"x"}}).AssertBadRequest(),
	} {
		if message := answer.JSON[map[string]string]()["message"]; !strings.Contains(message, want) {
			t.Errorf("message = %q, want %q in it", message, want)
		}
	}

}

func TestBatchesNeedMarketing(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"BILLING": "creem", "CREEM_PRODUCTS": "send_monthly=prod_send"}))
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	check(model.Update(client.Context(), &s.workspace, db.Values{"trial_ends_at": client.Now().Add(-time.Hour)}))
	subscribed(client, &s.workspace, models.PlanSend)

	answer := asMailgun(client, key).Post("/v3/acme.io/messages", ghostEmail("ana@example.com")).AssertBadRequest()
	if message := answer.JSON[map[string]string]()["message"]; !strings.Contains(message, "Marketing") {
		t.Errorf("message = %q", message)
	}
}

func TestATestModeEmailIsNotSent(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	email := ghostEmail("ana@example.com")
	email.Set("o:testmode", "yes")

	asMailgun(client, key).Post("/v3/acme.io/messages", email).AssertOK()

	client.AssertDatabaseCount("campaigns", 0)
	client.AssertDatabaseCount("messages", 0)
}

func TestABatchForLaterWaitsForItsTime(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	email := ghostEmail("ana@example.com")
	email.Set("o:deliverytime", client.Now().Add(2*time.Hour).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))

	asMailgun(client, key).Post("/v3/acme.io/messages", email).AssertOK()
	campaign := must(model.Query[models.Campaign]().First(client.Context()))
	if campaign.Status != models.CampaignScheduled {
		t.Fatalf("status = %s", campaign.Status)
	}

	client.Travel(3 * time.Hour)
	check(actions.LaunchDueCampaigns(client.Context()))
	if client.Refresh(&campaign); campaign.Status != models.CampaignSending || campaign.Total != 1 {
		t.Errorf("campaign = %s %d", campaign.Status, campaign.Total)
	}
}

func TestSesameMakesTheUnsubscribeLinkAnAppLeftToMailgun(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	app := asMailgun(client, key)
	aws := tests.FakeAWS(client)
	email := ghostEmail("ana@example.com")
	email.Del("h:List-Unsubscribe")
	email.Set("html", `<a href="%unsubscribe_url%">Leave</a>`)
	app.Post("/v3/acme.io/messages", email).AssertOK()
	check(campaigns.Feed(client.Context()))

	link := strings.Trim(headers(aws.Sent()[0].Headers)["List-Unsubscribe"], "<>")
	client.Get(link).AssertInertia("public/Unsubscribe").AssertProp("email", "ana@example.com").AssertProp("status", "subscribed")
	client.Post(link, nil).AssertOK()
	client.Get(link).AssertProp("status", "unsubscribed")
	client.Get(strings.Replace(link, "ana%40", "bo%40", 1)).AssertForbidden()

	email.Set("v:email-id", "post-2")
	app.Post("/v3/acme.io/messages", email).AssertOK()
	check(campaigns.Feed(client.Context()))
	if sent := aws.Sent(); len(sent) != 1 {
		t.Errorf("sent %d emails to someone who left", len(sent))
	}

	app.Delete("/v3/acme.io/unsubscribes/ana%40example.com").AssertOK()
	client.AssertDatabaseCount("relay_opt_outs", 0)
}

func TestAnAppTakesAnAddressOffTheBounceList(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	check(models.Suppress(client.Context(), s.workspace.ID, "gone@example.com", models.Bounced, "test", models.Origin{}))
	app := asMailgun(client, key)

	app.Delete("/v3/acme.io/complaints/gone@example.com").AssertOK()
	client.AssertDatabaseHas("suppressions", db.Values{"email": "gone@example.com"})
	app.Delete("/v3/acme.io/bounces/gone@example.com").AssertOK()
	client.AssertDatabaseMissing("suppressions", db.Values{"email": "gone@example.com"})
}

func TestWhatRelayedEmailsSaidIsForgottenAfterAWeek(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	asMailgun(client, key).Post("/v3/acme.io/messages", ghostEmail("ana@example.com")).AssertOK()
	check(campaigns.Feed(client.Context()))
	check(campaigns.Feed(client.Context()))

	client.Travel(8 * 24 * time.Hour)
	check(actions.ForgetRelayed(client.Context()))

	email := must(model.Query[models.RelayedEmail]().First(client.Context()))
	if email.Content.V.HTML != nil || email.Content.V.Text != nil || email.Content.V.Variables["email-id"] != "post-1" {
		t.Errorf("content = %+v", email.Content.V)
	}
	client.AssertDatabaseHas("campaign_recipients", db.Values{"email": "ana@example.com", "vars": nil})
}

func TestAMailgunFormWithAFileKeepsEveryRecipient(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	aws := tests.FakeAWS(client)

	asMailgun(client, s.key).Upload("/v3/acme.io/messages", url.Values{
		"from": {"hello@acme.io"}, "to": {"ana@example.com", "bo@example.com"}, "subject": {"Invoice"}, "text": {"  Indented\n"},
	}, webtest.FakeFile("attachment", "invoice.pdf", 1)).AssertOK()

	sent := aws.Sent()
	if len(sent) != 1 || len(sent[0].To) != 2 || *sent[0].Text != "  Indented\n" || len(sent[0].Attachments) != 1 || sent[0].Attachments[0].Filename != "invoice.pdf" {
		t.Errorf("sent = %+v", sent)
	}
}

func TestSuppressionsComeInFromAnotherServicesExport(t *testing.T) {
	client := tests.New(t)
	owner, workspace := tests.Member(client, models.Owner)
	check(models.Suppress(client.Context(), workspace.ID, "old@example.com", models.Bounced, "test", models.Origin{}))
	path := "/w/" + workspace.Slug + "/suppressions/imports"
	upload := func(content string) webtest.File {
		return webtest.File{Field: "file", Name: "bounces.csv", Content: []byte(content)}
	}

	client.ActingAs(&owner).Upload(path, nil, upload("\uFEFFaddress,code,error\nGone@Example.com,550,no such user\nold@example.com,550,\nnot an address,,\n")).
		AssertRedirectContains("")

	client.AssertDatabaseCount("suppressions", 2)
	client.AssertDatabaseHas("suppressions", db.Values{"email": "gone@example.com", "reason": models.Manual, "note": "From bounces.csv"})
	client.ActingAs(&owner).Upload(path, nil, upload("a,b\n1,2\n")).AssertInvalid("file")
}
