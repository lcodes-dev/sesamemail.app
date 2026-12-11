package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/aws"
)

// ProvisionStep is one line of the setup log a page shows while AWS resources are created.
type ProvisionStep struct {
	ID          uuid.UUID  `json:"id"`
	SubjectType string     `json:"subject_type"`
	SubjectID   uuid.UUID  `json:"subject_id"`
	Label       string     `json:"label"`
	Status      StepStatus `json:"status"`
	Detail      *string    `json:"detail"`
	CreatedAt   time.Time  `json:"created_at"`
}

type StepStatus string

const (
	StepRunning StepStatus = "running"
	StepOK      StepStatus = "ok"
	StepFailed  StepStatus = "failed"
)

// Subject is the record a step belongs to.
type Subject struct {
	Kind string
	ID   uuid.UUID
}

func StepsOf(ctx context.Context, subjects ...Subject) ([]ProvisionStep, error) {
	if len(subjects) == 0 {
		return []ProvisionStep{}, nil
	}

	return stepsOf(subjects).OrderBy("created_at").OrderBy("id").Get(ctx)
}

func ClearSteps(ctx context.Context, subjects ...Subject) error {
	if len(subjects) == 0 {
		return nil
	}

	_, err := stepsOf(subjects).Delete(ctx)

	return err
}

func stepsOf(subjects []Subject) *model.Builder[ProvisionStep] {
	return model.Query[ProvisionStep]().WhereGroup(func(q *model.Builder[ProvisionStep]) *model.Builder[ProvisionStep] {
		for _, subject := range subjects {
			q = q.OrWhereGroup(func(q *model.Builder[ProvisionStep]) *model.Builder[ProvisionStep] {
				return q.WhereEq("subject_type", subject.Kind).WhereEq("subject_id", subject.ID)
			})
		}
		return q
	})
}

// RecordAWSCall runs a workflow step's AWS call as a line of the setup log. A retried step reuses its line, so the log
// shows each call once with its latest outcome, and a throttled try leaves it running rather than failed.
func RecordAWSCall[T any](ctx context.Context, subject Subject, label string, work func() (T, error), detail func(T) *string) (T, error) {
	line, err := startStep(ctx, subject, label)
	if err != nil {
		return *new(T), err
	}

	value, workErr := work()
	var throttled *aws.ThrottledError
	switch {
	case workErr == nil:
		err = model.Update(ctx, &line, db.Values{"status": StepOK, "detail": detail(value)})
	case errors.As(workErr, &throttled):
		err = model.Update(ctx, &line, db.Values{"detail": "waiting for the SES rate limit"})
	default:
		err = model.Update(ctx, &line, db.Values{"status": StepFailed, "detail": workErr.Error()})
	}
	if err != nil {
		return value, err
	}

	return value, aws.StepError(workErr)
}

func startStep(ctx context.Context, subject Subject, label string) (ProvisionStep, error) {
	line, err := model.Query[ProvisionStep]().
		WhereEq("subject_type", subject.Kind).
		WhereEq("subject_id", subject.ID).
		WhereEq("label", label).
		First(ctx)
	if err == nil {
		return line, model.Update(ctx, &line, db.Values{"status": StepRunning, "detail": nil})
	}
	if !db.IsNotFound(err) {
		return line, err
	}

	line = ProvisionStep{
		SubjectType: subject.Kind,
		SubjectID:   subject.ID,
		Label:       label,
		Status:      StepRunning,
		CreatedAt:   date.Now(ctx),
	}

	return line, model.Create(ctx, &line)
}

// NoCallDetail is for a tracked call whose result says nothing worth logging.
func NoCallDetail[T any](T) *string { return nil }
