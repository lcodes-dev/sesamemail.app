package feature_test

import (
	"slices"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/audience"
	"app/campaigns"
	"app/dns"
	"app/mailbox"
	"app/models"
	"app/segments"
	"app/tests"
)

func person(client *laraveltest.Client, list *models.ContactList, email, name string, attributes map[string]any) models.Contact {
	contact, _ := must2(audience.Subscribe(client.Context(), list, audience.NewMember{Email: email, Name: name, Attributes: attributes},
		audience.Consent{Kind: models.ConsentAPI, Attested: true}))

	return contact
}

func when(field, op string, value any) models.Condition {
	return models.Condition{Field: field, Op: op, Value: value}
}

func TestEveryKindOfFilterFindsItsPeople(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, workspace := tests.Member(client, models.Owner)
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(ctx, &list))
	other := models.ContactList{WorkspaceID: workspace.ID, Name: "VIP"}
	check(model.Create(ctx, &other))
	ana := person(client, &list, "ana@gmail.com", "Ana Lima", map[string]any{"plan": "pro", "seats": 12, "renews": "2027-03-01"})
	bo := person(client, &list, "bo@hotmail.it", "", map[string]any{"plan": "Free", "seats": 2, "note": "100% off_er"})
	must2(audience.Subscribe(ctx, &other, audience.NewMember{Email: "bo@hotmail.it"}, audience.Consent{Kind: models.ConsentAPI, Attested: true}))
	check(model.Update(ctx, &bo, db.Values{"created_at": date.Now(ctx).AddDate(0, -3, 0)}))
	check(models.MarkEngaged(ctx, workspace.ID, ana.ID, models.EngagedClick, date.Now(ctx).AddDate(0, 0, -5)))
	check(models.MarkEngaged(ctx, workspace.ID, bo.ID, models.EngagedOpen, date.Now(ctx).AddDate(0, 0, -60)))

	for _, test := range []struct {
		condition models.Condition
		want      string
	}{
		{when("email", "is", "ANA@gmail.com"), "ana"},
		{when("email", "contains", "hotmail"), "bo"},
		{when("name", "exists", nil), "ana"},
		{when("name", "is_not", "Ana Lima"), "bo"},
		{when("domain", "in", []any{"gmail.com", "acme.io"}), "ana"},
		{when("provider", "is", "microsoft"), "bo"},
		{when("attribute.plan", "is", "free"), "bo"},
		{when("attribute.plan", "not_exists", nil), ""},
		{when("attribute.seats", "more_than", 9.0), "ana"},
		{when("attribute.plan", "more_than", 1.0), ""},
		{when("attribute.renews", "after", "2027-02-28"), "ana"},
		{when("attribute.note", "contains", "% off_"), "bo"},
		{when("attribute.note", "contains", "0_ o"), ""},
		{when("created_at", "within_days", 30.0), "ana"},
		{when("subscribed_at", "within_days", 1.0), "ana bo"},
		{when("clicked", "within_days", 7.0), "ana"},
		{when("clicked", "never", nil), "bo"},
		{when("engaged", "not_within_days", 30.0), "bo"},
		{when("tier", "in", "A,C"), "ana"},
		{when("tier", "is", "B"), "bo"},
		{when("list", "is", other.ID.String()), "bo"},
		{when("list", "is_not", other.ID.String()), "ana"},
		{models.Condition{Group: &models.Filter{Match: models.MatchAny, Conditions: []models.Condition{
			when("attribute.plan", "is", "pro"), when("provider", "is", "microsoft"),
		}}}, "ana bo"},
	} {
		preview, err := segments.Count(ctx, workspace.ID, list.ID, &models.Filter{Match: models.MatchAll, Conditions: []models.Condition{test.condition}})
		if err != nil {
			t.Errorf("%+v: %v", test.condition, err)
			continue
		}
		found := []string{}
		for _, person := range preview.Sample {
			name, _, _ := strings.Cut(person.Email, "@")
			found = append(found, name)
		}
		slices.Sort(found)
		if got := strings.Join(found, " "); got != test.want || preview.Count != len(found) {
			t.Errorf("%+v found %q (%d), want %q", test.condition, got, preview.Count, test.want)
		}
	}
}

func TestACampaignGoesToItsSegmentAsItWasAtLaunch(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	as := client.ActingAs(&s.owner)
	list := "/w/" + s.workspace.Slug + "/contact-lists/" + s.list.ID.String()
	only := func(email string) map[string]any {
		return map[string]any{"name": "One", "filter": map[string]any{"match": "all", "conditions": []any{map[string]any{"field": "email", "op": "is", "value": email}}}}
	}
	as.PostJSON(list+"/segments", only("")).AssertInvalid("filter")
	as.PostJSON(list+"/segment-previews", only("ana@example.com")).AssertOK().AssertJSONPath("count", 1).AssertJSONPath("sample.0.email", "ana@example.com")
	as.PostJSON(list+"/segments", only("ana@example.com"))
	segment := must(model.Query[models.Segment]().First(client.Context()))
	if segment.Count == nil || *segment.Count != 1 {
		t.Errorf("count = %v", segment.Count)
	}
	launch := s.wizard()
	launch["segment_id"], launch["launch"] = segment.ID, true
	as.PostJSON(campaignsPath(&s.workspace), launch)
	as.PutJSON(list+"/segments/"+segment.ID.String(), only("fay@example.com"))

	campaign := must(model.Query[models.Campaign]().First(client.Context()))
	check(campaigns.Feed(client.Context()))
	if campaign.Total != 1 || campaign.AudienceFilter.V.Conditions[0].Value != "ana@example.com" {
		t.Errorf("campaign = %d %+v", campaign.Total, campaign.AudienceFilter)
	}
	campaign = reloadCampaign(client, &campaign)
	check(model.Update(client.Context(), &campaign, db.Values{"status": models.CampaignSending}))
	as.DeleteJSON(list+"/segments/"+segment.ID.String(), nil).AssertInvalid("segment")
}

func TestThoseLikeliestToOpenGetACampaignFirst(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	fay := contactNamed(client, &s.workspace, "fay@example.com")
	check(models.MarkEngaged(client.Context(), s.workspace.ID, fay.ID, models.EngagedClick, date.Now(client.Context())))

	campaign := s.draft(client)
	check(actions.StartCampaign(client.Context(), &campaign, &s.sender))

	first := must(model.Related[models.CampaignRecipient](&campaign, "recipients").OrderBy("next_attempt_at").First(client.Context()))
	if first.Email != "fay@example.com" || first.Tier != models.TierA {
		t.Errorf("first = %s %s", first.Email, first.Tier)
	}
}

func TestAHostedDomainsProviderComesFromItsMailServers(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	fake := tests.FakeAWS(client)
	fake.Publish(dns.MX, "studio-hosted.io", "1 aspmx.l.google.com.")
	fake.Publish(dns.MX, "firm-hosted.io", "0 firm-hosted-io.mail.protection.outlook.com.")
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(client.Context(), &list))
	person(client, &list, "a@studio-hosted.io", "", nil)
	person(client, &list, "b@firm-hosted.io", "", nil)

	for domain, want := range map[string]models.Provider{
		"studio-hosted.io": models.Google, "firm-hosted.io": models.Microsoft, "yahoo.co.uk": models.Yahoo, "acme-elsewhere.io": models.OtherProvider,
	} {
		if got := must(mailbox.Of(client.Context(), domain)); got != want {
			t.Errorf("%s is at %s, want %s", domain, got, want)
		}
	}
	if !mailbox.Disposable("mailinator.com") || mailbox.Disposable("gmail.com") {
		t.Error("disposable domains aren't told apart")
	}
}
