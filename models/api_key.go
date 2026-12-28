package models

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"uuid"
)

const apiKeyPrefix = "ssm_live_"

type ApiKey struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	PublicID    string    `json:"public_id"`
	KeyHash     string    `json:"-"`
	Hint        string    `json:"hint"`
	// Scopes are what the key may do; ScopeAll covers what later versions add too.
	Scopes     db.JSON[[]Scope] `json:"scopes"`
	LastUsedAt *time.Time       `json:"last_used_at"`
	RevokedAt  *time.Time       `json:"revoked_at"`
	CreatedBy  *uuid.UUID       `json:"created_by"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

func (k ApiKey) AuthIdentifier() string    { return k.ID.String() }
func (k ApiKey) AuthPassword() string      { return "" }
func (k ApiKey) AuthRememberToken() string { return "" }

// Scope is one thing an API key may do.
type Scope string

const (
	ScopeAll      Scope = "*"
	ScopeSend     Scope = "send"
	ScopeMarket   Scope = "marketing"
	ScopeWebhooks Scope = "webhooks:manage"
	ScopeEvents   Scope = "events:write"
	ScopeStats    Scope = "stats:read"
)

// Scopes are what a key's access can be put together from.
var Scopes = []Scope{ScopeSend, ScopeMarket, ScopeWebhooks, ScopeEvents, ScopeStats}

func (k ApiKey) Allows(scope Scope) bool {
	return slices.Contains(k.Scopes.V, ScopeAll) || slices.Contains(k.Scopes.V, scope)
}

// IssueApiKey creates a key and returns its plaintext with it. Only the hash is stored, so the plaintext is shown once.
func IssueApiKey(ctx context.Context, workspace *Workspace, name string, scopes []Scope, user *User) (ApiKey, string, error) {
	publicID := strings.ToLower(str.Random(12))
	secret := str.Random(32)
	plaintext := apiKeyPrefix + publicID + "_" + secret

	key := ApiKey{
		WorkspaceID: workspace.ID,
		Name:        name,
		PublicID:    publicID,
		KeyHash:     HashToken(plaintext),
		Hint:        secret[len(secret)-4:],
		Scopes:      db.NewJSON(scopes),
		CreatedBy:   &user.ID,
	}

	return key, plaintext, model.Create(ctx, &key)
}

// ActiveApiKey finds the unrevoked key a plaintext belongs to.
func ActiveApiKey(ctx context.Context, plaintext string) (ApiKey, error) {
	if !strings.HasPrefix(plaintext, apiKeyPrefix) {
		return ApiKey{}, &db.NotFoundError{Table: "api_keys"}
	}

	return model.Query[ApiKey]().WhereEq("key_hash", HashToken(plaintext)).WhereNull("revoked_at").First(ctx)
}
