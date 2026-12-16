package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/queue"

	"app/jobs"
)

// All jobs run on the default queue with <= 60 s timeouts so they work cleanly on a single Laravel Cloud Managed Queue.
func TestAllJobsRunOnTheDefaultQueueWithinManagedQueueTimeout(t *testing.T) {
	for _, job := range []interface{ JobOptions() queue.Options }{
		jobs.SendMessage{},
		jobs.ImportContacts{},
		jobs.SendConfirmation{},
	} {
		opts := job.JobOptions()
		if opts.Queue != "default" {
			t.Errorf("%T runs on %q; want %q", job, opts.Queue, "default")
		}
		if opts.Timeout > 60*time.Second {
			t.Errorf("%T timeout = %v; want <= 60s", job, opts.Timeout)
		}
	}
}

func TestAConfirmationEmailThatFailsIsTriedAgain(t *testing.T) {
	options := jobs.SendConfirmation{}.JobOptions()
	if options.Tries != 3 || len(options.Backoff) == 0 {
		t.Errorf("options = %+v; want 3 tries with a backoff", options)
	}
}
