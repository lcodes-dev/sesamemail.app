package feature_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/aws"
	"app/aws/fake"
	"app/models"
	"app/ses/ingest"
	"app/tests"
)

func notification(topic string, event map[string]any) aws.QueueMessage {
	body := must(json.Marshal(map[string]any{
		"Type":      "Notification",
		"MessageId": "sns-1",
		"TopicArn":  topic,
		"Message":   string(must(json.Marshal(event))),
	}))

	return aws.QueueMessage{MessageID: "sqs-1", ReceiptHandle: "handle", Body: string(body)}
}

var topic = "arn:aws:sns:eu-west-1:" + fake.AccountID + ":sesame-events"

func bounce(configurationSet string) map[string]any {
	return map[string]any{
		"eventType": "Bounce",
		"mail": map[string]any{
			"timestamp":   "2026-12-03T10:00:00Z",
			"messageId":   "ses-elsewhere",
			"destination": []string{"gone@example.com"},
			"headers":     []any{map[string]any{"name": "Subject", "value": "Hi"}},
			"tags":        map[string]any{"ses:configuration-set": []string{configurationSet}},
		},
		"bounce": map[string]any{
			"bounceType":        "Permanent",
			"bounceSubType":     "General",
			"bouncedRecipients": []any{map[string]any{"emailAddress": "Gone@Example.com", "diagnosticCode": "550 5.1.1 user unknown"}},
			"timestamp":         "2026-12-03T10:00:05Z",
			"remoteMtaIp":       "203.0.113.9",
		},
	}
}

// ingestible is a sending workspace and the connection region its events arrive in.
func ingestible(client *laraveltest.Client) (sendingSetup, models.ConnectionRegion) {
	s := sendingWorkspace(client)

	return s, s.region
}

func events(client *laraveltest.Client, workspace *models.Workspace) []models.EmailEvent {
	return must(model.Related[models.EmailEvent](workspace, "email_events").OrderBy("received_at").Get(client.Context()))
}

func TestASendsEventsAreStoredAndAttributed(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()

	check(client.Tick("ses.ingest"))

	message := firstMessage(client, &s.workspace)
	stored := events(client, &s.workspace)
	if len(stored) != 2 || stored[0].EventType != models.SendEvent || stored[1].EventType != models.DeliveryEvent {
		t.Fatalf("events = %+v", stored)
	}
	for _, event := range stored {
		if *event.MessageID != message.ID || event.Stream != models.TransactionalStream {
			t.Errorf("event = %s %s", *event.MessageID, event.Stream)
		}
	}
	if last := messageNow(client, message).LastEvent; *last != "delivery" {
		t.Errorf("last event = %s", *last)
	}
	client.AssertDatabaseHas("usage_daily", db.Values{"metric": "delivered", "count": 1})
}

func TestEventsWithoutAKnownMessageAreExternalAndSanitised(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)

	check(ingest.Ingest(client.Context(), &region, notification(topic, bounce(*s.region.ConfigSet))))

	event := events(client, &s.workspace)[0]
	if event.Stream != models.ExternalStream || event.Recipient != "gone@example.com" || *event.Detail != "Permanent · General · 550 5.1.1 user unknown" {
		t.Errorf("event = %s %s %s", event.Stream, event.Recipient, *event.Detail)
	}
	payload := string(event.Payload.V)
	if strings.Contains(payload, "headers") || strings.Contains(payload, "ses:configuration-set") {
		t.Errorf("payload kept headers or tags: %s", payload)
	}
}

func TestARepeatedSNSDeliveryIsStoredOnce(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)
	message := notification(topic, bounce(*s.region.ConfigSet))

	check(ingest.Ingest(client.Context(), &region, message))
	check(ingest.Ingest(client.Context(), &region, message))

	client.AssertDatabaseCount("email_events", 1)
}

func TestUnknownSourcesAndConfigurationSetsAreDropped(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)
	malformed := notification(topic, map[string]any{})
	malformed.Body = "not json"

	for _, message := range []aws.QueueMessage{
		notification("arn:aws:sns:eu-west-1:999:other", bounce(*s.region.ConfigSet)),
		notification(topic, bounce("someone-else")),
		malformed,
	} {
		check(ingest.Ingest(client.Context(), &region, message))
	}

	client.AssertDatabaseEmpty("email_events")
	for _, reason := range []string{"unregistered_source", "unregistered_config_set", "malformed"} {
		client.AssertDatabaseHas("ingest_drops", db.Values{"reason": reason, "count": 1})
	}
}

func TestAQueueSesameCannotReadDegradesTheConnection(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	tests.FakeAWS(client).Deny("sqs:ReceiveMessage")

	check(client.Tick("ses.ingest"))

	if connection := must(models.ConnectionOf(client.Context(), &s.workspace)); connection.Status != models.ConnectionDegraded {
		t.Errorf("status = %s", connection.Status)
	}
}

func TestHardBouncesSuppressTheAddressButSimulatorOnesDoNot(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)
	simulated := bounce(*s.region.ConfigSet)
	simulated["bounce"].(map[string]any)["bouncedRecipients"] = []any{map[string]any{"emailAddress": "bounce@simulator.amazonses.com"}}
	simulatedMessage := notification(topic, simulated)
	simulatedMessage.Body = strings.Replace(simulatedMessage.Body, "sns-1", "sns-2", 1)

	check(ingest.Ingest(client.Context(), &region, notification(topic, bounce(*s.region.ConfigSet))))
	check(ingest.Ingest(client.Context(), &region, simulatedMessage))

	suppressed := must(model.Related[models.Suppression](&s.workspace, "suppressions").Get(client.Context()))
	if len(suppressed) != 1 || suppressed[0].Email != "gone@example.com" || suppressed[0].EmailEventID == nil ||
		*suppressed[0].Detail != "Address refused by the receiving server" {
		t.Errorf("suppressed = %+v", suppressed)
	}
}

func TestOldEventsReceiptsAndDeliveriesArePruned(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
	check(client.Tick("ses.ingest"))

	client.Travel(31 * 24 * time.Hour)
	check(ingest.Prune(client.Context()))

	client.AssertDatabaseEmpty("email_events")
	client.AssertDatabaseEmpty("inbound_receipts")
}

func TestOneFailingRegionDoesNotStopEventsFromTheOthers(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	tests.SendingRegion(client, &s.workspace, "us-east-1")
	fake := tests.FakeAWS(client)
	fake.BreakIn("eu-west-1", "sqs:ReceiveMessage")
	fake.Deliver("us-east-1", "sesame-events", bounce(*s.region.ConfigSet))

	check(client.Tick("ses.ingest"))

	stored := events(client, &s.workspace)
	if len(stored) != 1 || stored[0].Region != "us-east-1" {
		t.Errorf("events = %+v", stored)
	}
}

func TestAQueueSesameCanReadAgainMakesTheConnectionReady(t *testing.T) {
	client := tests.New(t)
	s := sendingWorkspace(client)
	tests.SendingRegion(client, &s.workspace, "us-east-1")
	fake := tests.FakeAWS(client)
	status := func() models.ConnectionStatus {
		return must(models.ConnectionOf(client.Context(), &s.workspace)).Status
	}
	fake.DenyIn("eu-west-1", "sqs:ReceiveMessage")

	check(client.Tick("ses.ingest"))
	if status() != models.ConnectionDegraded {
		t.Fatalf("status = %s; want degraded while eu-west-1 is denied", status())
	}

	fake.AllowIn("eu-west-1", "sqs:ReceiveMessage")
	check(client.Tick("ses.ingest"))
	if status() != models.ConnectionReady {
		t.Errorf("status = %s; want ready once eu-west-1 reads again", status())
	}
}
