package feature_test

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/jobs"
	"app/models"
	"app/tests"
)

// admitted is a send to to, admitted through the API with the queue faked, so its job hasn't run.
func admitted(client *laraveltest.Client, to string) (models.Workspace, models.Message) {
	s := sendingWorkspace(client)
	client.WithToken(s.key).
		PostJSON("/v1/send", map[string]any{"from": "hello@acme.io", "to": []string{to}, "subject": "Hi", "text": "Hello"}).
		AssertAccepted()

	return s.workspace, firstMessage(client, &s.workspace)
}

func messageNow(client *laraveltest.Client, message models.Message) models.Message {
	return must(model.Find[models.Message](client.Context(), message.ID))
}

func sesSends(client *laraveltest.Client) int {
	return tests.FakeAWS(client).CallsTo("ses:SendEmail")
}

func claimed(client *laraveltest.Client, message *models.Message) {
	check(model.Update(client.Context(), message, db.Values{"state": models.Sending, "claimed_at": date.Now(client.Context())}))
}

func TestAdmissionQueuesTheSend(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	_, message := admitted(client, "a@example.com")

	queued.AssertPushed(func(job queuetest.Job[jobs.SendMessage]) bool { return job.Job.MessageID == message.ID })
}

func TestAnAcceptedSendKeepsTheSESIDAndDropsTheContent(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

	message = messageNow(client, message)
	if message.State != models.Accepted || message.SesMessageID == nil {
		t.Errorf("message = %s %v", message.State, message.SesMessageID)
	}
	client.AssertDatabaseMissing("transient_payloads", db.Values{"message_id": message.ID})
	client.AssertDatabaseHas("send_attempts", db.Values{"message_id": message.ID, "outcome": models.AttemptAccepted})
	if sends := sesSends(client); sends != 1 {
		t.Errorf("SES sends = %d", sends)
	}
}

func TestADefiniteRejectionIsFinal(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a+reject@example.com")

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

	message = messageNow(client, message)
	if message.State != models.Rejected || *message.StateReason != "ses_rejected:MessageRejected" {
		t.Errorf("message = %s %v", message.State, *message.StateReason)
	}
	client.AssertDatabaseMissing("transient_payloads", db.Values{"message_id": message.ID})
}

func TestAmbiguousTransportOutcomesAreUncertainAndNeverResent(t *testing.T) {
	for _, to := range []string{"a+timeout@example.com", "a+error@example.com", "a+noid@example.com"} {
		t.Run(to, func(t *testing.T) {
			client := tests.New(t)
			queuetest.New(client)
			_, message := admitted(client, to)

			client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()
			client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

			message = messageNow(client, message)
			if message.State != models.Uncertain || *message.StateReason != "transport_ambiguous" {
				t.Errorf("message = %s %v", message.State, *message.StateReason)
			}
			if sends := sesSends(client); sends != 1 {
				t.Errorf("SES sends = %d", sends)
			}
		})
	}
}

func TestThrottlingReleasesTheSendUntilTheRetriesRunOut(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a+throttle@example.com")

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertReleased()
	throttled := messageNow(client, message)
	if throttled.State != models.Queued || throttled.ThrottleCount != 1 {
		t.Errorf("throttled = %s %d", throttled.State, throttled.ThrottleCount)
	}

	check(model.Update(client.Context(), &throttled, db.Values{"throttle_count": 5}))
	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()
	message = messageNow(client, message)
	if message.State != models.Rejected || *message.StateReason != "throttled" {
		t.Errorf("message = %s %v", message.State, *message.StateReason)
	}
}

func TestASendFoundMidFlightIsUncertainWithoutCallingSES(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")
	claimed(client, &message)

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

	message = messageNow(client, message)
	if message.State != models.Uncertain || *message.StateReason != "recovered_sending_attempt" {
		t.Errorf("message = %s %v", message.State, *message.StateReason)
	}
	if sends := sesSends(client); sends != 0 {
		t.Errorf("SES sends = %d", sends)
	}
}

func TestExpiredContentIsRejectedWithoutCallingSES(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")
	must(model.Query[models.TransientPayload]().WhereEq("message_id", message.ID).Delete(client.Context()))

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

	if reason := messageNow(client, message).StateReason; *reason != "payload_expired" {
		t.Errorf("reason = %s", *reason)
	}
	if sends := sesSends(client); sends != 0 {
		t.Errorf("SES sends = %d", sends)
	}
}

func TestPausedWorkspacesHoldTheirSends(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	workspace, message := admitted(client, "a@example.com")
	check(model.Update(client.Context(), &workspace, db.Values{"sending_status": models.Paused}))

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertReleased()

	if state := messageNow(client, message).State; state != models.Queued {
		t.Errorf("state = %s", state)
	}
	if sends := sesSends(client); sends != 0 {
		t.Errorf("SES sends = %d", sends)
	}
}

func TestOrphanedSendsAreDispatchedAgainOnce(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	admitted(client, "a@example.com")

	client.Travel(11 * time.Minute)
	check(jobs.RequeueOrphans(client.Context()))
	client.Travel(time.Minute)
	check(jobs.RequeueOrphans(client.Context()))

	queued.AssertPushedTimes[jobs.SendMessage](2)
}

func TestNothingIsRequeuedWhileTheQueueIsBehind(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	s := sendingWorkspace(client)
	for range 3 {
		client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
	}
	waiting := func() int {
		return must(db.Table("jobs").Count(client.Context()))
	}
	if waiting() != 3 {
		t.Fatalf("jobs = %d", waiting())
	}

	client.Travel(11 * time.Minute)
	check(jobs.RequeueOrphans(client.Context()))

	if waiting() != 3 {
		t.Errorf("jobs after the sweep = %d; want the 3 already waiting", waiting())
	}
}

func TestStaleClaimsBecomeUncertain(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")
	claimed(client, &message)

	client.Travel(6 * time.Minute)
	check(jobs.GiveUpStaleClaims(client.Context()))

	message = messageNow(client, message)
	if message.State != models.Uncertain || *message.StateReason != "recovered_stale_claim" {
		t.Errorf("message = %s %v", message.State, *message.StateReason)
	}
}

func TestASendThatNeverReachedSESIsRetried(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")
	tests.FakeAWS(client).FailNext("ses:SendEmail", 1)

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertFailed()

	if message = messageNow(client, message); message.State != models.Queued {
		t.Errorf("state = %s; want queued", message.State)
	}
	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()
	if message = messageNow(client, message); message.State != models.Accepted {
		t.Errorf("state after the retry = %s; want accepted", message.State)
	}
}

func TestASendThatKeepsFailingEndsRejected(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")
	tests.FakeAWS(client).FailNext("ses:SendEmail", 1)
	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertFailed()

	check(jobs.SendMessage{MessageID: message.ID}.Failed(client.Context(), errors.New("SES unreachable")))

	if message = messageNow(client, message); message.State != models.Rejected || message.StateReason == nil || *message.StateReason != "send_failed" {
		t.Errorf("state = %s %v; want rejected send_failed", message.State, message.StateReason)
	}
}

func TestEachSendWaitsForTheRegionsNextSlot(t *testing.T) {
	client := tests.New(t)
	client.Freeze()
	queued := queuetest.New(client)
	s := sendingWorkspace(client)
	for range 30 {
		client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
	}

	// 14 a second at a 0.9 share is one send every 79 ms.
	jobs := queued.Pushed[jobs.SendMessage]()
	last := jobs[len(jobs)-1]
	if last.Queue != "default" || last.Delay < 2200*time.Millisecond || last.Delay > 2400*time.Millisecond {
		t.Errorf("last send on %q waits %v; want about 2.3 s on default", last.Queue, last.Delay)
	}
	if first := jobs[0]; first.Delay != 0 {
		t.Errorf("the first send waits %v; want none", first.Delay)
	}
}

func TestASendThatRunsLateTakesANewSlot(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, message := admitted(client, "a@example.com")

	client.Travel(time.Minute)
	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertReleased()

	message = messageNow(client, message)
	if message.State != models.Queued || message.SendAfter == nil || message.SendAfter.Before(date.Now(client.Context()).Add(-2*time.Second)) {
		t.Errorf("message = %s, send after %v", message.State, message.SendAfter)
	}
	if sends := sesSends(client); sends != 0 {
		t.Errorf("SES sends = %d", sends)
	}
}
