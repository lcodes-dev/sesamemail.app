// Package workflows holds the long-running AWS setup: connecting an account, wiring its regions, provisioning
// workspaces in them, verifying identities and following production access reviews.
package workflows

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/models"
)

var All = []any{
	ConnectAws{},
	EnableRegion{},
	WireRegion{},
	RequestProductionAccess{},
	VerifyIdentity{},
	EnableReceiving{},
}

// ErrSuperseded stops a workflow run once newer credentials are saved: a later run owns the connection now.
var ErrSuperseded = errors.New("superseded by newer credentials")

// CurrentConnection is the connection, as long as its credentials are still the version a run started with.
func CurrentConnection(ctx context.Context, id uuid.UUID, credentialVersion int32) (models.AwsConnection, error) {
	connection, err := model.Find[models.AwsConnection](ctx, id)
	if err == nil && connection.CredentialVersion != credentialVersion {
		err = workflow.Fatal(ErrSuperseded)
	}

	return connection, err
}

// RecordAWSCall runs a workflow step's AWS call as a line of the setup log. A retried step reuses its line, so the log
// shows each call once with its latest outcome, and a throttled try leaves it running rather than failed.
func RecordAWSCall[T any](ctx context.Context, subject models.Subject, label string, work func() (T, error), detail func(T) *string) (T, error) {
	line, err := startStep(ctx, subject, label)
	if err != nil {
		return *new(T), err
	}

	value, workErr := work()
	var throttled *aws.ThrottledError
	switch {
	case workErr == nil:
		err = model.Update(ctx, &line, db.Values{"status": models.StepOK, "detail": detail(value)})
	case errors.As(workErr, &throttled):
		err = model.Update(ctx, &line, db.Values{"detail": "waiting for the SES rate limit"})
	default:
		err = model.Update(ctx, &line, db.Values{"status": models.StepFailed, "detail": workErr.Error()})
	}
	if err != nil {
		return value, err
	}

	return value, stepError(workErr)
}

func startStep(ctx context.Context, subject models.Subject, label string) (models.ProvisionStep, error) {
	line, _, err := model.UpdateOrCreate[models.ProvisionStep](ctx,
		db.Values{"subject_type": subject.Kind, "subject_id": subject.ID, "label": label},
		db.Values{"status": models.StepRunning, "detail": nil},
	)

	return line, err
}

// NoCallDetail is for a tracked call whose result says nothing worth logging.
func NoCallDetail[T any](T) *string { return nil }

// stepError fails a workflow step at once on a missing permission, which won't fix itself, and retries a
// throttled one later rather than holding a worker.
func stepError(err error) error {
	var denied *aws.AccessDenied
	var throttled *aws.ThrottledError
	switch {
	case errors.As(err, &denied):
		return workflow.Fatal(err)
	case errors.As(err, &throttled):
		return workflow.RetryAfter(5*time.Second, err)
	}

	return err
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

// withoutResult adapts a call that returns only an error to RecordAWSCall.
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
