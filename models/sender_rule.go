package models

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

type SenderRuleKind string

const (
	RuleBlock SenderRuleKind = "block"
	RuleAllow SenderRuleKind = "allow"
)

// SenderRule keeps mail from a sender out of the inbox, or lets an allowed sender past SES's spam verdict.
type SenderRule struct {
	ID          uuid.UUID      `json:"id"`
	WorkspaceID uuid.UUID      `json:"workspace_id"`
	Pattern     string         `json:"pattern"`
	Kind        SenderRuleKind `json:"kind"`
	Source      string         `json:"source" db:",default"`
	Reason      *string        `json:"reason"`
	Hits        int32          `json:"hits" db:",default"`
	LastHitAt   *time.Time     `json:"last_hit_at"`
	CreatedBy   *uuid.UUID     `json:"created_by"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

// NormalizeSenderPattern accepts an email address or a domain, lowercased and trimmed, with domains written as @domain.
func NormalizeSenderPattern(raw string) (string, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" || len(raw) > 254 {
		return "", false
	}
	if domain, ok := strings.CutPrefix(raw, "@"); ok {
		if !validSenderDomain(domain) {
			return "", false
		}
		return "@" + domain, true
	}
	if strings.Contains(raw, "@") {
		address, err := mail.ParseAddress(raw)
		if err != nil || address.Address != raw || address.Name != "" {
			return "", false
		}
		local, domain, ok := strings.Cut(raw, "@")
		if !ok || local == "" || !validSenderDomain(domain) {
			return "", false
		}
		return raw, true
	}
	if !validSenderDomain(raw) {
		return "", false
	}

	return "@" + raw, true
}

func validSenderDomain(domain string) bool {
	if len(domain) == 0 || len(domain) > 253 || !strings.Contains(domain, ".") {
		return false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}

	return true
}

// MatchSenderRule finds the rule for an email address, checking the exact address before its domain.
func MatchSenderRule(ctx context.Context, workspaceID uuid.UUID, email string) (*SenderRule, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, nil
	}
	rule, err := model.Query[SenderRule]().
		WhereEq("workspace_id", workspaceID).
		WhereEq("pattern", email).
		First(ctx)
	if err == nil {
		return &rule, nil
	} else if !db.IsNotFound(err) {
		return nil, err
	}
	_, domain, ok := strings.Cut(email, "@")
	if !ok || domain == "" {
		return nil, nil
	}
	rule, err = model.Query[SenderRule]().
		WhereEq("workspace_id", workspaceID).
		WhereEq("pattern", "@"+domain).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &rule, nil
}

// RecordSenderRuleHit counts one email the rule matched.
func RecordSenderRuleHit(ctx context.Context, ruleID uuid.UUID) error {
	now := date.Now(ctx)
	_, err := db.Exec(ctx, "update sender_rules set hits = hits + 1, last_hit_at = ?, updated_at = ? where id = ?", now, now, ruleID)

	return err
}

// UpsertSenderRule creates or updates the rule for a pattern in a workspace.
func UpsertSenderRule(ctx context.Context, workspaceID uuid.UUID, pattern string, kind SenderRuleKind, reason *string, userID uuid.UUID) (SenderRule, error) {
	normalized, ok := NormalizeSenderPattern(pattern)
	if !ok {
		return SenderRule{}, fmt.Errorf("invalid sender rule pattern %q", pattern)
	}
	now := date.Now(ctx)
	_, err := db.Exec(ctx, `
		insert into sender_rules (id, workspace_id, pattern, kind, source, reason, hits, created_by, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, 0, ?, ?, ?)
		on conflict (workspace_id, pattern) do update set
			kind = excluded.kind,
			source = excluded.source,
			reason = excluded.reason,
			updated_at = excluded.updated_at`,
		uuid.NewV7(), workspaceID, normalized, kind, "manual", reason, userID, now, now)
	if err != nil {
		return SenderRule{}, err
	}
	rule, err := model.Query[SenderRule]().
		WhereEq("workspace_id", workspaceID).
		WhereEq("pattern", normalized).
		First(ctx)

	return rule, err
}

// BlocksOwnDomain reports whether a sender rule pattern would match one of the workspace's own verified sending domains.
func BlocksOwnDomain(ctx context.Context, workspaceID uuid.UUID, pattern string) (bool, error) {
	domain := pattern
	if at := strings.LastIndex(pattern, "@"); at >= 0 {
		domain = pattern[at+1:]
	}
	if domain == "" {
		return false, nil
	}

	return model.Query[Identity]().
		WhereEq("workspace_id", workspaceID).
		WhereEq("name", domain).
		Scope(VerifiedSendingDomains).
		Exists(ctx)
}
