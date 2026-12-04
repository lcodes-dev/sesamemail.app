package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"uuid"
)

const apiKeyPrefix = "ssm_live_"

type ApiKey struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Name        string     `json:"name"`
	PublicID    string     `json:"public_id"`
	KeyHash     string     `json:"-"`
	Hint        string     `json:"hint"`
	Scope       Scope      `json:"scope"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedBy   *uuid.UUID `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

type Scope string

const (
	FullScope Scope = "full"
	SendScope Scope = "send"
	ReadScope Scope = "read"
)

// IssueApiKey creates a key and returns its plaintext with it. Only the hash is stored, so the plaintext is shown once.
func IssueApiKey(ctx context.Context, workspace *Workspace, name string, scope Scope, user *User) (ApiKey, string, error) {
	publicID := strings.ToLower(str.Random(12))
	secret := str.Random(32)
	plaintext := apiKeyPrefix + publicID + "_" + secret

	key := ApiKey{
		WorkspaceID: workspace.ID,
		Name:        name,
		PublicID:    publicID,
		KeyHash:     HashToken(plaintext),
		Hint:        secret[len(secret)-4:],
		Scope:       scope,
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

func (k *ApiKey) Can(scope Scope) bool {
	return k.Scope == FullScope || k.Scope == scope
}
