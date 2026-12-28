package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestAnEmailCanBeScheduledAndCancelled(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	s := sendingWorkspace(client)
	later := email("giulia@example.com")
	later["send_at"] = date.Now(client.Context()).Add(3 * 24 * time.Hour)
	client.WithToken(s.key).PostJSON("/v1/send", later).AssertAccepted().AssertJSONPath("state", "scheduled")
	message := firstMessage(client, &s.workspace)
	path := "/v1/messages/" + message.ID.String()

	check(jobs.SendMessage{MessageID: message.ID}.Handle(client.Context()))
	if sent := tests.FakeAWS(client).Sent(); len(sent) != 0 {
		t.Fatal("it went out early")
	}
	if region := must(model.Find[models.ConnectionRegion](client.Context(), s.region.ID)); region.Sent24h != 0 {
		t.Errorf("it took %v of today's quota", region.Sent24h)
	}
	client.WithToken(s.key).DeleteJSON(path, nil).AssertOK().AssertJSONPath("state", "cancelled")
	client.WithToken(s.key).GetJSON(path).AssertOK().AssertJSONPath("state", "cancelled")
	client.WithToken(s.key).DeleteJSON(path, nil).AssertConflict()

	client.Travel(3 * 24 * time.Hour)
	check(actions.ReleaseScheduled{MessageID: message.ID}.Handle(client.Context()))
	if message = firstMessage(client, &s.workspace); message.State != models.Cancelled {
		t.Errorf("a cancelled message became %s", message.State)
	}
}

func TestAScheduledEmailGoesOutWhenItsTimeComes(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	s := sendingWorkspace(client)
	later := email("giulia@example.com")
	later["send_at"] = date.Now(client.Context()).Add(40 * 24 * time.Hour)
	client.WithToken(s.key).PostJSON("/v1/send", later).AssertUnprocessable()
	later["send_at"] = date.Now(client.Context()).Add(10 * 24 * time.Hour)
	client.WithToken(s.key).PostJSON("/v1/send", later).AssertAccepted()
	message := firstMessage(client, &s.workspace)

	client.Travel(10 * 24 * time.Hour)
	check(jobs.PruneExpiredPayloads(client.Context()))
	check(actions.ReleaseScheduled{MessageID: message.ID}.Handle(client.Context()))
	check(jobs.SendMessage{MessageID: message.ID}.Handle(client.Context()))

	if message = firstMessage(client, &s.workspace); message.State != models.Accepted {
		t.Errorf("message = %s", message.State)
	}
	client.WithToken(s.key).DeleteJSON("/v1/messages/"+message.ID.String(), nil).AssertConflict()
}

func TestABatchSendsWhatItCan(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	s := sendingWorkspace(client)
	batch := map[string]any{"messages": []any{email("Giulia@Example.com"), email("not an address"), email("bo@example.com")}}
	as := client.WithToken(s.key).WithHeader("Idempotency-Key", "nightly")

	first := as.PostJSON("/v1/send/batch", batch).AssertAccepted().AssertJSONPath("data.0.state", "queued").AssertJSONPath("data.1.error.code", "validation")
	again := as.PostJSON("/v1/send/batch", batch).AssertAccepted()

	type result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if a, b := first.JSON[result](), again.JSON[result](); a.Data[2].ID == "" || a.Data[2].ID != b.Data[2].ID {
		t.Errorf("ids = %v then %v", a, b)
	}
	if count := must(model.Related[models.Message](&s.workspace, "messages").Count(client.Context())); count != 2 {
		t.Errorf("%d messages, want 2", count)
	}
}

func TestStatsCountWhatHappened(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	_, key := issued(client, &s.workspace, &s.owner)
	campaign := s.sending(client, "ana@example.com", "bo@example.com")
	feedAll(client, &campaign)
	deliverEvents(client)

	as := client.WithToken(key)
	as.Get("/v1/stats").AssertOK().AssertJSONPath("data.0.sent", campaign.Sent).AssertJSONPath("data.0.complained", 0)
	as.Get("/v1/stats?group_by=campaign").AssertOK().AssertJSONPath("data.0.name", campaign.Name).AssertJSONPath("data.0.sent", campaign.Sent)
	as.Get("/v1/stats?group_by=provider&stream=transactional").AssertOK().AssertJSONCount("data", 0)
	as.Get("/v1/stats?group_by=weather").AssertUnprocessable()
	as.Get("/v1/stats?from=2020-01-01&to=2020-01-02&group_by=day").AssertOK().AssertJSONCount("data", 0)
}
