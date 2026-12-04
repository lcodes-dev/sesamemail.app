package billing

import (
	"context"

	"uuid"
)

// Billing meters sends. Admit runs inside the admission transaction, so a denial rolls the message back.
type Billing interface {
	Admit(ctx context.Context, workspaceID, reference uuid.UUID, sends int) (*Denial, error)
	Release(ctx context.Context, workspaceID, reference uuid.UUID, sends int) error
}

// Denial is why billing refused a send: Code is the API error code.
type Denial struct {
	Code    string
	Message string
}

// Free permits every send: a self-hosted installation without SaaS billing.
type Free struct{}

func (Free) Admit(context.Context, uuid.UUID, uuid.UUID, int) (*Denial, error) { return nil, nil }

func (Free) Release(context.Context, uuid.UUID, uuid.UUID, int) error { return nil }
