package models

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/auth"
	"uuid"
)

type LimitRequest struct {
	ID             uuid.UUID          `json:"id"`
	Number         int64              `json:"number" db:",default"`
	WorkspaceID    uuid.UUID          `json:"workspace_id"`
	Region         string             `json:"region"`
	Kind           LimitRequestKind   `json:"kind"`
	CurrentQuota   int32              `json:"current_quota"`
	RequestedQuota int32              `json:"requested_quota"`
	UseCase        string             `json:"use_case"`
	Status         LimitRequestStatus `json:"status"`
	DecidedBy      *uuid.UUID         `json:"decided_by"`
	DecidedAt      *time.Time         `json:"decided_at"`
	DecisionNote   *string            `json:"decision_note"`
	CreatedBy      *uuid.UUID         `json:"created_by"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

type LimitRequestKind string

const (
	LeaveSandbox LimitRequestKind = "leave_sandbox"
	Increase     LimitRequestKind = "increase"
)

type LimitRequestStatus string

const (
	RequestPending  LimitRequestStatus = "pending"
	RequestApproved LimitRequestStatus = "approved"
	RequestDenied   LimitRequestStatus = "denied"
)

func (r *LimitRequest) Reference() string {
	return fmt.Sprintf("REQ-%04d", r.Number)
}

func CreateLimitRequest(workspace *Workspace) auth.Ability[User] {
	ability := roleAbility(workspace, "Only workspace owners and admins can ask for higher limits.", Owner, Admin)

	return func(ctx context.Context, user *User) error {
		if workspace.Mode != Tenant {
			return auth.DenyAsNotFound()
		}

		return ability(ctx, user)
	}
}
