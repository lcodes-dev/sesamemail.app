package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"uuid"
)

// SimulatorDomain is SES's mailbox simulator: its bounces and complaints are tests, never real addresses to suppress.
const SimulatorDomain = "simulator.amazonses.com"

type Suppression struct {
	ID          uuid.UUID         `json:"id"`
	WorkspaceID uuid.UUID         `json:"workspace_id"`
	Email       string            `json:"email"`
	Reason      SuppressionReason `json:"reason"`
	Source      *string           `json:"source"`
	CreatedBy   *uuid.UUID        `json:"created_by"`
	CreatedAt   time.Time         `json:"created_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

type SuppressionReason string

const (
	Bounced    SuppressionReason = "bounce"
	Complained SuppressionReason = "complaint"
	Manual     SuppressionReason = "manual"
)

// Suppress adds an address to the workspace's suppression list. Suppressing an address twice keeps the first reason.
func Suppress(ctx context.Context, workspaceID uuid.UUID, email string, reason SuppressionReason, source string, createdBy *uuid.UUID) error {
	_, err := db.Table("suppressions").InsertOrIgnore(ctx, db.Values{
		"id":           uuid.NewV7(),
		"workspace_id": workspaceID,
		"email":        strings.ToLower(email),
		"reason":       reason,
		"source":       source,
		"created_by":   createdBy,
		"created_at":   date.Now(ctx),
	})

	return err
}
