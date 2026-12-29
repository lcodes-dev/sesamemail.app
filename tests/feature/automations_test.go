package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/audience"
	"app/automations"
	"app/events"
	"app/models"
	"app/tests"
)

type automationSetup struct {
	campaignSetup
	automation models.Automation
}

// automate turns on an automation that sends the setup's email in every send step without one of its own.
func automate(client *laraveltest.Client, flow models.Flow) automationSetup {
	s := automationSetup{campaignSetup: setupCampaign(client)}
	withEmail(flow.Steps, &s.version)
	if flow.Trigger.Type == "" {
		flow.Trigger = models.Trigger{Type: models.OnEvent, Event: "signed_up"}
	}
	s.automation = models.Automation{
		WorkspaceID: s.workspace.ID, Name: "Onboarding", Kind: models.MarketingAutomation, ListID: &s.list.ID,
		FromAddress: "news@acme.io", Draft: db.NewJSON(flow),
	}
	check(model.Create(client.Context(), &s.automation))
	if reason := must(automations.Publish(client.Context(), &s.workspace, &s.automation, &s.owner)); reason != "" {
		panic(reason)
	}

	return s
}

func withEmail(steps []models.Step, version *models.TemplateVersion) {
	for i := range steps {
		if steps[i].Type == models.SendStep {
			steps[i].TemplateVersionID = &version.ID
		}
		withEmail(steps[i].Yes, version)
		withEmail(steps[i].No, version)
	}
}

func (s *automationSetup) track(client *laraveltest.Client, email, name string, properties map[string]any) {
	must(audience.Track(client.Context(), s.workspace.ID, audience.Tracked{Member: audience.NewMember{Email: email}, Name: name, Properties: properties}))
}

// goOn does what's due for everyone in the automation, and returns the newest person's way through it.
func (s *automationSetup) goOn(client *laraveltest.Client) models.Enrollment {
	ctx := client.Context()
	people := must(model.Query[models.Enrollment]().WhereEq("automation_id", s.automation.ID).OrderBy("id").Get(ctx))
	for _, person := range people {
		client.Attempt(automations.Advance{EnrollmentID: person.ID}).AssertSucceeded()
	}

	return must(model.Query[models.Enrollment]().With("steps").WhereEq("automation_id", s.automation.ID).OrderByDesc("id").First(ctx))
}

func outcomes(enrollment models.Enrollment) string {
	var words []string
	for _, step := range enrollment.Steps {
		words = append(words, step.StepID+":"+string(step.Outcome))
	}

	return strings.Join(words, " ")
}

func TestAnAutomationSendsWaitsAndSendsAgain(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{
		{ID: "hello", Type: models.SendStep, Subject: "Welcome to {{ event.plan }}"},
		{ID: "pause", Type: models.WaitStep, Amount: 2, Unit: models.Days},
		{ID: "again", Type: models.SendStep},
	}})

	s.track(client, "ana@example.com", "signed_up", map[string]any{"plan": "Pro"})
	s.goOn(client)
	person := s.goOn(client)
	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 1 || sent[0].Subject != "Welcome to Pro" || person.Status != models.Enrolled {
		t.Fatalf("sent = %+v, status %s", sent, person.Status)
	}

	client.Travel(49 * time.Hour)
	person = s.goOn(client)
	if got := len(tests.FakeAWS(client).Sent()); got != 2 || person.Status != models.EnrollmentDone || outcomes(person) != "hello:sent pause:waited again:sent" {
		t.Errorf("sent %d, status %s, steps %s", got, person.Status, outcomes(person))
	}
	s.track(client, "ana@example.com", "signed_up", nil)
	if again := s.goOn(client); again.ID != person.ID {
		t.Error("the same person started a second time")
	}
}

func TestAnAutomationWaitsForAnEvent(t *testing.T) {
	flow := func() models.Flow {
		return models.Flow{Steps: []models.Step{
			{ID: "wait", Type: models.WaitForStep, Event: "bought", Amount: 3, Unit: models.Days,
				Yes: []models.Step{{ID: "thanks", Type: models.UpdateStep, Set: map[string]string{"customer": "yes"}}},
				No:  []models.Step{{ID: "nudge", Type: models.SendStep}},
			},
			{ID: "after", Type: models.UpdateStep, Set: map[string]string{"finished": "yes"}},
		}}
	}

	t.Run("it came", func(t *testing.T) {
		client := tests.New(t)
		s := automate(client, flow())
		s.track(client, "ana@example.com", "signed_up", nil)
		s.goOn(client)
		s.track(client, "ana@example.com", "bought", nil)
		person := s.goOn(client)
		if outcomes(person) != "wait:waited wait:yes thanks:done after:done" || person.Status != models.EnrollmentDone {
			t.Errorf("steps %s", outcomes(person))
		}
		contact := must(model.Find[models.Contact](client.Context(), person.ContactID))
		if contact.Attributes.V["customer"] != "yes" || contact.Attributes.V["finished"] != "yes" {
			t.Errorf("attributes = %v", contact.Attributes.V)
		}
	})
	t.Run("it never came", func(t *testing.T) {
		client := tests.New(t)
		s := automate(client, flow())
		s.track(client, "ana@example.com", "signed_up", nil)
		s.goOn(client)
		client.Travel(73 * time.Hour)
		if person := s.goOn(client); outcomes(person) != "wait:waited wait:no nudge:sent after:done" {
			t.Errorf("steps %s", outcomes(person))
		}
	})
}

func TestAnAutomationAsksAboutTheContact(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{
		{ID: "ask", Type: models.IfStep, Filter: &models.Filter{Conditions: []models.Condition{{Field: "attribute.plan", Op: "is", Value: "pro"}}},
			Yes: []models.Step{{ID: "end", Type: models.ExitStep}}},
		{ID: "sell", Type: models.SendStep},
	}})
	must2(audience.Upsert(client.Context(), s.workspace.ID, audience.NewMember{Email: "ana@example.com", Attributes: map[string]any{"plan": "pro"}}))

	s.track(client, "ana@example.com", "signed_up", nil)
	if person := s.goOn(client); outcomes(person) != "ask:yes end:done" {
		t.Errorf("steps %s", outcomes(person))
	}
	s.track(client, "fay@example.com", "signed_up", nil)
	if person := s.goOn(client); outcomes(person) != "ask:no sell:sent" {
		t.Errorf("steps %s", outcomes(person))
	}
}

func TestAnAutomationAsksWhetherTheLastEmailWasOpened(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{
		{ID: "hello", Type: models.SendStep},
		{ID: "pause", Type: models.WaitStep, Amount: 1, Unit: models.Days},
		{ID: "ask", Type: models.IfStep, LastEmail: models.OpenEvent},
	}})
	s.track(client, "ana@example.com", "signed_up", nil)
	person := s.goOn(client)
	check(model.Create(client.Context(), &models.EmailEvent{
		WorkspaceID: s.workspace.ID, Region: s.sender.Region, MessageID: person.Steps[0].MessageID, Stream: models.MarketingStream,
		EventType: models.OpenEvent, Recipient: "ana@example.com", SesMessageID: "x", Payload: db.NewJSON(json.RawMessage("{}")),
		OccurredAt: client.Now(), ReceivedAt: client.Now(),
	}))

	client.Travel(25 * time.Hour)
	if person := s.goOn(client); outcomes(person) != "hello:sent pause:waited ask:yes" {
		t.Errorf("steps %s", outcomes(person))
	}
}

func TestAnAutomationGivesPeopleTimeToOpen(t *testing.T) {
	for name, after := range map[string]struct {
		opens bool
		steps string
	}{
		"they open it": {true, "hello:sent ask:waited ask:yes fan:done"},
		"they don't":   {false, "hello:sent ask:waited ask:no nudge:done"},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			s := automate(client, models.Flow{Steps: []models.Step{
				{ID: "hello", Type: models.SendStep},
				{ID: "ask", Type: models.IfStep, LastEmail: models.OpenEvent, Amount: 3, Unit: models.Days,
					Yes: []models.Step{{ID: "fan", Type: models.UpdateStep, Set: map[string]string{"fan": "yes"}}},
					No:  []models.Step{{ID: "nudge", Type: models.UpdateStep, Set: map[string]string{"fan": "no"}}}},
			}})
			s.track(client, "ana@example.com", "signed_up", nil)
			person := s.goOn(client)
			if outcomes(person) != "hello:sent ask:waited" {
				t.Fatalf("steps %s", outcomes(person))
			}
			if !after.opens {
				client.Travel(73 * time.Hour)
			} else {
				client.Travel(time.Hour)
				open := models.EmailEvent{
					WorkspaceID: s.workspace.ID, Region: s.sender.Region, MessageID: person.Steps[0].MessageID, Stream: models.MarketingStream,
					EventType: models.OpenEvent, Recipient: "ana@example.com", SesMessageID: "x", Payload: db.NewJSON(json.RawMessage("{}")),
					OccurredAt: client.Now(), ReceivedAt: client.Now(),
				}
				check(model.Create(client.Context(), &open))
				activity, _ := open.Activity(&person.ContactID)
				check(automations.React(client.Context(), activity))
			}
			if person := s.goOn(client); outcomes(person) != after.steps {
				t.Errorf("steps %s", outcomes(person))
			}
		})
	}
}

func TestAnAutomationStartsFromAListAndSaysWhatIsLeft(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	ctx := client.Context()
	other := models.ContactList{WorkspaceID: s.workspace.ID, Name: "Customers"}
	check(model.Create(ctx, &other))
	owner := client.ActingAs(&s.owner)
	base := "/w/" + s.workspace.Slug + "/automations"

	owner.Get(base + "/create").AssertOK()
	owner.Get(base+"/create?recipe=trial").AssertOK().AssertProp("arrived", false)
	must(audience.Track(ctx, s.workspace.ID, audience.Tracked{Member: audience.NewMember{Email: "ana@example.com"}, Name: "trial_ending"}))
	owner.Get(base+"/create?recipe=trial").AssertProp("arrived", true)

	owner.PostJSON(base, map[string]any{"recipe": "welcome", "time_zone": "Europe/Rome", "list_id": other.ID})
	automation := must(model.Query[models.Automation]().First(ctx))
	if automation.ListID == nil || *automation.ListID != other.ID {
		t.Errorf("list = %v", automation.ListID)
	}
	owner.Get(base+"/"+automation.ID.String()).AssertProp("todos.0.where", "s1").AssertProp("todos.1.where", "s3")
	owner.Get(listPath(&s.workspace, &other)).AssertProp("welcome.id", automation.ID.String())
}

func TestPeopleLeaveAnAutomationEarly(t *testing.T) {
	flow := func() models.Flow {
		return models.Flow{LeaveOn: "bought", Steps: []models.Step{
			{ID: "pause", Type: models.WaitStep, Amount: 1, Unit: models.Days}, {ID: "hello", Type: models.SendStep},
		}}
	}
	for name, leave := range map[string]func(*laraveltest.Client, *automationSetup, *models.Contact){
		"unsubscribed": func(client *laraveltest.Client, s *automationSetup, contact *models.Contact) {
			check(audience.Unsubscribe(client.Context(), &s.list, contact, audience.Consent{Kind: models.ConsentUnsubscribed}))
		},
		"bought": func(client *laraveltest.Client, s *automationSetup, contact *models.Contact) {
			s.track(client, contact.Email, "bought", nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			s := automate(client, flow())
			s.track(client, "ana@example.com", "signed_up", nil)
			person := s.goOn(client)
			contact := must(model.Find[models.Contact](client.Context(), person.ContactID))
			leave(client, &s, &contact)
			client.Travel(25 * time.Hour)
			person = s.goOn(client)
			if person.Status != models.EnrollmentLeft || person.Reason == nil || *person.Reason != name || len(tests.FakeAWS(client).Sent()) != 0 {
				t.Errorf("status %s, reason %v", person.Status, person.Reason)
			}
		})
	}
}

func TestJoiningAListStartsAnAutomation(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Trigger: models.Trigger{Type: models.OnJoined}, Steps: []models.Step{{ID: "hello", Type: models.SendStep}}})
	ctx := client.Context()
	contact, _ := must2(audience.Subscribe(ctx, &s.list, audience.NewMember{Email: "new@example.com"}, audience.Consent{Kind: models.ConsentAPI}))
	if must(model.Query[models.Enrollment]().Count(ctx)) != 0 {
		t.Error("somebody who hasn't confirmed started")
	}
	must(audience.Confirm(ctx, &s.list, &contact, audience.Consent{Kind: models.ConsentConfirmed}))
	s.goOn(client)
	if sent := tests.FakeAWS(client).Sent(); len(sent) != 1 || sent[0].To[0] != "new@example.com" || len(sent[0].Headers) == 0 {
		t.Errorf("sent = %+v", sent)
	}
}

func TestSomebodyWhoIsOnNoListGetsNoMarketing(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{{ID: "hello", Type: models.SendStep}}})
	s.track(client, "stranger@example.com", "signed_up", nil)
	if person := s.goOn(client); person.Status != models.EnrollmentLeft || len(tests.FakeAWS(client).Sent()) != 0 {
		t.Errorf("status = %s", person.Status)
	}
}

func TestAPausedAutomationKeepsPeopleWhereTheyAre(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{
		{ID: "pause", Type: models.WaitStep, Amount: 1, Unit: models.Hours}, {ID: "hello", Type: models.SendStep},
	}})
	s.track(client, "ana@example.com", "signed_up", nil)
	s.goOn(client)
	owner := client.ActingAs(&s.owner)
	path := "/w/" + s.workspace.Slug + "/automations/" + s.automation.ID.String()
	owner.PostJSON(path+"/pause", nil)
	client.Travel(2 * time.Hour)
	if person := s.goOn(client); person.Status != models.Enrolled || len(person.Steps) != 1 {
		t.Errorf("steps %s", outcomes(person))
	}
	owner.DeleteJSON(path+"/pause", nil)
	if person := s.goOn(client); person.Status != models.EnrollmentDone {
		t.Errorf("status = %s", person.Status)
	}
}

func TestEverybodyWaitsWhileTheSenderCannotSend(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{{ID: "hello", Type: models.SendStep}}})
	check(model.Update(client.Context(), &s.sender, db.Values{"status": models.IdentityFailed}))
	s.track(client, "ana@example.com", "signed_up", nil)
	person := s.goOn(client)
	client.Refresh(&s.automation)
	if person.Status != models.Enrolled || person.WakeAt == nil || s.automation.Problem == nil {
		t.Fatalf("status %s, problem %v", person.Status, s.automation.Problem)
	}
	check(model.Update(client.Context(), &s.sender, db.Values{"status": models.IdentityVerified}))
	client.Travel(time.Hour)
	person = s.goOn(client)
	client.Refresh(&s.automation)
	if person.Status != models.EnrollmentDone || s.automation.Problem != nil {
		t.Errorf("status %s, problem %v", person.Status, s.automation.Problem)
	}
}

func TestAnAutomationTellsYourApp(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{{ID: "pause", Type: models.WaitStep, Amount: 1, Unit: models.Hours}}})
	ctx := client.Context()
	endpoint := models.WebhookEndpoint{WorkspaceID: s.workspace.ID, URL: "https://app.example/hook", Enabled: true}
	check(model.Create(ctx, &endpoint))
	s.automation.Draft.V.Steps = []models.Step{{ID: "tell", Type: models.WebhookStep, EndpointID: &endpoint.ID}}
	if reason := must(automations.Publish(ctx, &s.workspace, &s.automation, &s.owner)); reason != "" {
		t.Fatal(reason)
	}
	s.track(client, "ana@example.com", "signed_up", map[string]any{"plan": "pro"})
	s.goOn(client)
	delivery := must(model.Query[models.WebhookDelivery]().WhereEq("event_type", events.AutomationStep).First(ctx))
	if body := string(must(json.Marshal(delivery.Payload.V))); !strings.Contains(body, "ana@example.com") || !strings.Contains(body, `"plan":"pro"`) {
		t.Errorf("payload = %s", body)
	}
}

func TestPeopleFinishTheVersionTheyStarted(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{
		{ID: "pause", Type: models.WaitStep, Amount: 1, Unit: models.Days}, {ID: "hello", Type: models.SendStep},
	}})
	s.track(client, "ana@example.com", "signed_up", nil)
	s.goOn(client)

	owner := client.ActingAs(&s.owner)
	path := "/w/" + s.workspace.Slug + "/automations/" + s.automation.ID.String()
	flow := s.automation.Draft.V
	flow.Steps = []models.Step{{ID: "new", Type: models.UpdateStep, Set: map[string]string{"seen": "2"}}}
	save := map[string]any{"name": "Onboarding 2", "kind": "marketing", "list_id": s.list.ID, "from_address": "news@acme.io", "draft": flow}
	owner.PutJSON(path, save).AssertRedirectContains("")
	owner.PostJSON(path+"/versions", nil).AssertRedirectContains("")

	client.Travel(25 * time.Hour)
	if person := s.goOn(client); outcomes(person) != "pause:waited hello:sent" {
		t.Errorf("the first went through %s", outcomes(person))
	}
	s.track(client, "fay@example.com", "signed_up", nil)
	if person := s.goOn(client); outcomes(person) != "new:done" {
		t.Errorf("the second went through %s", outcomes(person))
	}
}

func TestPublishingSaysWhatIsMissing(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	owner := client.ActingAs(&s.owner)
	base := "/w/" + s.workspace.Slug + "/automations"
	owner.PostJSON(base, map[string]any{"recipe": "welcome", "time_zone": "Europe/Rome"})
	automation := must(model.Query[models.Automation]().First(client.Context()))
	if automation.ListID == nil || automation.FromAddress != "news@acme.io" || len(automation.Draft.V.Steps) != 3 {
		t.Errorf("automation = %+v", automation)
	}
	path := base + "/" + automation.ID.String()
	owner.PostJSON(path+"/versions", nil).AssertInvalid("automation")
	client.Refresh(&automation)
	if automation.Status != models.AutomationDraft {
		t.Errorf("status = %s", automation.Status)
	}
	owner.Get(path).AssertOK()
	owner.Get(base).AssertOK()
}

func TestVeryManyPeopleStartALittleLater(t *testing.T) {
	client := tests.New(t)
	setPolicy(client, models.PolicyAutomationEntries, 2)
	s := automate(client, models.Flow{Steps: []models.Step{{ID: "seen", Type: models.UpdateStep, Set: map[string]string{"a": "b"}}}})
	for _, email := range []string{"ana@example.com", "fay@example.com", "eve@example.com"} {
		s.track(client, email, "signed_up", nil)
	}
	s.goOn(client)
	done := must(model.Query[models.Enrollment]().WhereEq("status", models.EnrollmentDone).Count(client.Context()))
	if done != 1 {
		t.Errorf("%d people went through at once", done)
	}
	client.Travel(2 * time.Minute)
	if person := s.goOn(client); person.Status != models.EnrollmentDone {
		t.Errorf("status = %s", person.Status)
	}
}

func TestAppsReportEvents(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{
		Trigger: models.Trigger{Type: models.OnEvent, Event: "signed_up", Where: map[string]string{"plan": "pro"}},
		Steps:   []models.Step{{ID: "hello", Type: models.SendStep}},
	})
	_, token := issued(client, &s.workspace, &s.owner)
	api := client.WithToken(token)

	api.PostJSON("/v1/events", map[string]any{"email": "Ana@Example.com", "name": "signed_up", "properties": map[string]any{"plan": "free"}, "attributes": map[string]any{"city": "Rome"}}).AssertStatus(http.StatusAccepted)
	ctx := client.Context()
	if must(model.Query[models.Enrollment]().Count(ctx)) != 0 {
		t.Error("the wrong plan started it")
	}
	api.PostJSON("/v1/events", map[string]any{"email": "new@example.com", "name": "signed_up", "properties": map[string]any{"plan": "pro"}}).AssertStatus(http.StatusAccepted)
	if must(model.Query[models.Enrollment]().Count(ctx)) != 1 {
		t.Error("the event started nothing")
	}
	newcomer := must(model.Query[models.Contact]().With("lists").WhereEq("email", "new@example.com").First(ctx))
	if len(newcomer.Lists) != 0 {
		t.Error("an event put somebody on a list")
	}
	api.PostJSON("/v1/events", map[string]any{"email": "ana@example.com", "name": "Signed Up"}).AssertStatus(http.StatusUnprocessableEntity)
	api.PostJSON("/v1/events", map[string]any{"email": "ana@example.com", "name": "big", "properties": map[string]any{"text": strings.Repeat("x", 9000)}}).AssertStatus(http.StatusUnprocessableEntity)

	batch := api.PostJSON("/v1/events/batch", map[string]any{"events": []map[string]any{
		{"email": "ana@example.com", "name": "opened_app"}, {"email": "nonsense", "name": "opened_app"},
	}}).AssertStatus(http.StatusAccepted).JSON[struct {
		Data []struct {
			ID    string `json:"id"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"data"`
	}]()
	if len(batch.Data) != 2 || batch.Data[0].ID == "" || batch.Data[1].Error == nil {
		t.Errorf("batch = %+v", batch)
	}

	ana := must(model.Query[models.Contact]().WhereEq("email", "ana@example.com").First(ctx))
	client.ActingAs(&s.owner).Get("/w/" + s.workspace.Slug + "/contacts/" + ana.ID.String()).AssertOK()
	entries := must(models.TimelineOf(ctx, &ana, client.Now().Add(time.Hour)))
	if len(entries) != 3 || entries[0].Kind != "event" || *entries[0].Title != "opened_app" {
		t.Errorf("timeline = %+v", entries)
	}
}

func TestAppsStartAndStopAnAutomation(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Trigger: models.Trigger{Type: models.OnAPI}, Steps: []models.Step{
		{ID: "pause", Type: models.WaitStep, Amount: 1, Unit: models.Hours}, {ID: "hello", Type: models.SendStep},
	}})
	_, token := issued(client, &s.workspace, &s.owner)
	api := client.WithToken(token)
	path := "/v1/automations/" + s.automation.ID.String() + "/enrollments"
	type answer struct {
		Started bool `json:"started"`
	}
	if first := api.PostJSON(path, map[string]any{"email": "ana@example.com"}).AssertStatus(http.StatusAccepted).JSON[answer](); !first.Started {
		t.Error("they didn't start")
	}
	if second := api.PostJSON(path, map[string]any{"email": "ana@example.com"}).JSON[answer](); second.Started {
		t.Error("they started twice")
	}
	api.DeleteJSON(path+"/ana@example.com", nil).AssertNoContent()
	client.Travel(2 * time.Hour)
	if person := s.goOn(client); person.Status != models.EnrollmentLeft {
		t.Errorf("status = %s", person.Status)
	}
}

func TestWhatAnAutomationUsesStays(t *testing.T) {
	client := tests.New(t)
	s := automate(client, models.Flow{Steps: []models.Step{{ID: "hello", Type: models.SendStep}}})
	owner := client.ActingAs(&s.owner)
	owner.DeleteJSON("/w/"+s.workspace.Slug+"/contact-lists/"+s.list.ID.String(), nil).AssertInvalid("list")
	template := must(model.Find[models.Template](client.Context(), s.version.TemplateID))
	owner.DeleteJSON(templatePath(&s.workspace, &template), nil).AssertInvalid("template")

	// Switching the automation to a new list and template frees the superseded version's references.
	ctx := client.Context()
	nextList := models.ContactList{WorkspaceID: s.workspace.ID, Name: "Other"}
	check(model.Create(ctx, &nextList))
	nextTemplate := models.Template{WorkspaceID: s.workspace.ID, Name: "Other email", Slug: "other-email", Kind: models.TemplateMarketing}
	check(model.Create(ctx, &nextTemplate))
	nextVersion := must(actions.SaveVersion(ctx, &nextTemplate, actions.Draft{
		Subject: "Hi",
		HTML:    `<p>Hi</p><a href="{{ unsubscribe_url }}">Leave</a>`,
	}, actions.Author{}))
	check(actions.Approve(ctx, &nextTemplate, &nextVersion, &s.owner))
	flow := models.Flow{
		Trigger: models.Trigger{Type: models.OnEvent, Event: "signed_up"},
		Steps:   []models.Step{{ID: "hello", Type: models.SendStep, TemplateVersionID: &nextVersion.ID}},
	}
	check(model.Update(ctx, &s.automation, db.Values{"list_id": nextList.ID, "draft": db.NewJSON(flow)}))
	if problem := must(automations.Publish(ctx, &s.workspace, &s.automation, &s.owner)); problem != "" {
		t.Fatal(problem)
	}

	owner.DeleteJSON("/w/"+s.workspace.Slug+"/contact-lists/"+s.list.ID.String(), nil).AssertRedirectContains("/contact-lists")
	owner.DeleteJSON(templatePath(&s.workspace, &template), nil).AssertRedirectContains("/templates")
}

func TestAnAIAppDraftsAnAutomation(t *testing.T) {
	client := tests.New(t)
	workspace, token := connectedApp(client, models.Owner)
	result := structured(callTool(client, token, "draft_automation", map[string]any{
		"name": "Trial ending", "kind": "account",
		"flow": map[string]any{
			"trigger": map[string]any{"type": "event", "event": "trial_ending"},
			"steps": []map[string]any{{"id": "ask", "type": "wait_for", "event": "bought", "amount": 2, "unit": "days",
				"no": []map[string]any{{"id": "nudge", "type": "send"}}}},
		},
	}))
	automation := must(model.Query[models.Automation]().WhereEq("workspace_id", workspace.ID).First(client.Context()))
	if automation.Status != models.AutomationDraft || len(automation.Draft.V.Steps[0].No) != 1 || !strings.Contains(result["to_fix"].(string), "not written yet") {
		t.Errorf("result = %v, automation = %+v", result, automation)
	}
}
