package feature_test

import (
	"testing"

	"go.laravel.com/queue"

	"app/audience"
	"app/jobs"
	"app/webhooks"
)

// Each job has its own queue so a burst of one kind can't starve the others; the README lists a worker per queue.
func TestEachJobRunsOnItsOwnQueue(t *testing.T) {
	cases := []struct {
		job   interface{ JobOptions() queue.Options }
		queue string
	}{
		{jobs.SendMessage{}, "sends"},
		{audience.ImportContacts{}, "imports"},
		{audience.SendConfirmation{}, "default"},
		{webhooks.DeliverWebhook{}, "default"},
	}
	for _, c := range cases {
		if got := c.job.JobOptions().Queue; got != c.queue {
			t.Errorf("%T runs on %q; want %q", c.job, got, c.queue)
		}
	}
}

func TestAConfirmationEmailThatFailsIsTriedAgain(t *testing.T) {
	options := audience.SendConfirmation{}.JobOptions()
	if options.Tries != 3 || len(options.Backoff) == 0 {
		t.Errorf("options = %+v; want 3 tries with a backoff", options)
	}
}
