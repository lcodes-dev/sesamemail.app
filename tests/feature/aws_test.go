package feature_test

import (
	"encoding/json"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"uuid"

	"app/aws"
	"app/services"
	"app/tests"
)

// target gives each call its own connection, so its own control-plane bucket.
func target(region string) aws.Target {
	return aws.Target{Connection: uuid.NewV7(), Region: region}
}

func outgoing(to string) aws.OutgoingEmail {
	return aws.OutgoingEmail{
		From:             "hello@acme.io",
		To:               []string{to},
		Subject:          "Hi",
		Text:             new("Hello"),
		ConfigurationSet: "sesame-acme",
	}
}

func eventTypes(messages []aws.SNSMessage) []string {
	var types []string
	for _, message := range messages {
		var event struct{ EventType string }
		check(json.Unmarshal([]byte(message.Message), &event))
		types = append(types, event.EventType)
	}

	return types
}

func TestSendsPublishEventsToTheRegionTopic(t *testing.T) {
	client := tests.New(t)
	fake, ctx := tests.FakeAWS(client), client.Context()
	eu := target("eu-west-1")

	email := outgoing("someone@example.com")
	email.Cc = []string{"bounce@example.com"}
	if outcome := must(fake.SendEmail(ctx, eu, email)); outcome.Kind != aws.Accepted {
		t.Fatalf("outcome = %+v", outcome)
	}

	received := fake.PopNotifications("eu-west-1", "sesame-events")
	if got := eventTypes(received); len(got) != 3 || got[0] != "Send" || got[1] != "Delivery" || got[2] != "Bounce" {
		t.Errorf("event types = %v", got)
	}
	if others := fake.PopNotifications("us-east-1", "sesame-events"); len(others) != 0 {
		t.Errorf("us-east-1 received %d messages", len(others))
	}
}

func TestSpecialRecipientsChooseTheSendOutcome(t *testing.T) {
	client := tests.New(t)
	fake, ctx := tests.FakeAWS(client), client.Context()
	eu := target("eu-west-1")

	for to, want := range map[string]aws.SendOutcomeKind{
		"a+timeout@example.com":  aws.TimedOut,
		"a+throttle@example.com": aws.Throttled,
		"a+reject@example.com":   aws.Rejected,
	} {
		if outcome := must(fake.SendEmail(ctx, eu, outgoing(to))); outcome.Kind != want {
			t.Errorf("%s: outcome = %+v, want %s", to, outcome, want)
		}
	}
	if calls := fake.CallsTo("ses:SendEmail"); calls != 3 {
		t.Errorf("SendEmail calls = %d", calls)
	}
}

func TestIdentitiesVerifyAfterTwentySeconds(t *testing.T) {
	client := tests.New(t)
	fake, ctx := tests.FakeAWS(client), client.Context()

	created := must(fake.CreateEmailIdentity(ctx, target("eu-west-1"), "Acme.io", ""))
	if created.Verified || len(created.DkimTokens) != 3 {
		t.Errorf("created = %+v", created)
	}
	must(fake.CreateEmailIdentity(ctx, target("eu-west-1"), "fail.acme.io", ""))

	client.Travel(21 * time.Second)

	identity := must(fake.EmailIdentity(ctx, target("eu-west-1"), "acme.io"))
	if !identity.Verified || identity.DkimTokens[0] != created.DkimTokens[0] {
		t.Errorf("identity = %+v", identity)
	}
	if failing := must(fake.EmailIdentity(ctx, target("eu-west-1"), "fail.acme.io")); failing.DkimStatus != aws.DkimFailed {
		t.Errorf("failing = %+v", failing)
	}
	if other := must(fake.EmailIdentity(ctx, target("us-east-1"), "acme.io")); other != nil {
		t.Errorf("us-east-1 has %+v", other)
	}
}

func TestOnlyTheHomeRegionHasProductionAccess(t *testing.T) {
	client := tests.New(t)
	fake, ctx := tests.FakeAWS(client), client.Context()

	if home := must(fake.Account(ctx, target("eu-west-1"))); !home.ProductionAccess {
		t.Error("the home region is in the sandbox")
	}
	if sandbox := must(fake.Account(ctx, target("us-east-1"))); sandbox.ProductionAccess || sandbox.Max24h != 200 {
		t.Errorf("sandbox = %+v", sandbox)
	}
}

func TestTheFakeIsRefusedInProduction(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production"}))

	if _, err := services.From(client.Context()).AWS(); err == nil {
		t.Error("the fake ran in production")
	}
}
