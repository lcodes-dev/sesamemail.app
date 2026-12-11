// Package workflows holds the long-running AWS setup: connecting an account, wiring its regions, provisioning
// workspaces in them, verifying identities and following production access reviews.
package workflows

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/workflow"
)

var All = []any{
	ConnectAws{},
	EnableRegion{},
	WireRegion{},
	RequestProductionAccess{},
	VerifyIdentity{},
	EnableReceiving{},
}

// keyed is a workflow that runs at most once at a time per key.
type keyed interface{ Key() string }

func startOnce(ctx context.Context, w keyed) error {
	_, err := workflow.StartOnce(ctx, w.Key(), w)

	return err
}

func failureMessage(err error) string {
	if failed, ok := errors.AsType[*workflow.StepFailedError](err); ok {
		return failed.Err
	}

	return err.Error()
}

// backoff doubles from a minute up to an hour.
func backoff(attempt int) time.Duration {
	return min(time.Minute<<min(attempt, 6), time.Hour)
}

func stringPointer(text string) *string { return &text }

// withoutResult adapts a call that returns only an error to models.RecordAWSCall.
func withoutResult(err error) (struct{}, error) { return struct{}{}, err }

// ignoreNotFound lets a Failed hook skip a record that was deleted while the run was in flight.
func ignoreNotFound(err error) error {
	if db.IsNotFound(err) {
		return nil
	}

	return err
}

// waitAll waits for every task, so none is left running, and returns the first failure.
func waitAll[T any](tasks []*workflow.Task[T]) error {
	var first error
	for _, task := range tasks {
		if _, err := task.Wait(); err != nil && first == nil {
			first = err
		}
	}

	return first
}
