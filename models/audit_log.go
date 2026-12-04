package models

import (
	"context"
	"net/netip"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

type AuditLog struct {
	ID          uuid.UUID               `json:"id"`
	WorkspaceID *uuid.UUID              `json:"workspace_id"`
	ActorType   ActorType               `json:"actor_type"`
	ActorID     *uuid.UUID              `json:"actor_id"`
	Action      string                  `json:"action"`
	TargetType  *string                 `json:"target_type"`
	TargetID    *string                 `json:"target_id"`
	IP          *netip.Addr             `json:"ip"`
	Summary     db.JSON[map[string]any] `json:"summary"`
	CreatedAt   time.Time               `json:"created_at"`
}

type ActorType string

const (
	ActorUser          ActorType = "user"
	ActorAPIKey        ActorType = "api_key"
	ActorToken         ActorType = "token"
	ActorSystem        ActorType = "system"
	ActorPlatformAdmin ActorType = "platform_admin"
)

// Audit is one entry for the audit log, recorded with Record.
type Audit struct {
	ActorType   ActorType
	ActorID     *uuid.UUID
	Action      string
	WorkspaceID *uuid.UUID
	TargetType  string
	TargetID    string
	IP          string
	Summary     map[string]any
}

func (a Audit) Record(ctx context.Context) (AuditLog, error) {
	actorType := a.ActorType
	if impersonation, ok := CurrentImpersonation(ctx); ok && actorType == ActorUser && a.ActorID != nil && impersonation.AdminID == *a.ActorID {
		actorType = ActorPlatformAdmin
	}

	entry := AuditLog{
		WorkspaceID: a.WorkspaceID,
		ActorType:   actorType,
		ActorID:     a.ActorID,
		Action:      a.Action,
		TargetType:  optional(a.TargetType),
		TargetID:    optional(a.TargetID),
		IP:          parseIP(a.IP),
		Summary:     db.NewJSON(redact(a.Summary)),
		CreatedAt:   date.Now(ctx),
	}

	return entry, model.Create(ctx, &entry)
}

var secretKeys = []string{"password", "secret", "token", "api_key", "access_key"}

func redact(summary map[string]any) map[string]any {
	redacted := make(map[string]any, len(summary))
	for key, value := range summary {
		redacted[key] = redactValue(key, value)
	}

	return redacted
}

func redactValue(key string, value any) any {
	for _, secret := range secretKeys {
		if strings.Contains(strings.ToLower(key), secret) {
			return "[redacted]"
		}
	}

	switch value := value.(type) {
	case map[string]any:
		return redact(value)
	case []any:
		items := make([]any, len(value))
		for i, item := range value {
			items[i] = redactValue("", item)
		}
		return items
	}

	return value
}

func parseIP(ip string) *netip.Addr {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return nil
	}

	return &addr
}

func optional(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}
