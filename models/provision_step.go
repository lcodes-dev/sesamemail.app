package models

import (
	"context"
	"time"

	"go.laravel.com/model"
	"uuid"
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
