package models

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"uuid"
)

const tokenPrefix = "ssm_pat_"

// PersonalAccessToken lets an AI harness act for a user over MCP, optionally in one workspace only.
type PersonalAccessToken struct {
	ID          uuid.UUID          `json:"id"`
	UserID      uuid.UUID          `json:"user_id"`
	WorkspaceID *uuid.UUID         `json:"workspace_id"`
	Name        string             `json:"name"`
	PublicID    string             `json:"public_id"`
	TokenHash   string             `json:"-"`
	Hint        string             `json:"hint"`
	Abilities   db.JSON[[]Ability] `json:"abilities"`
	LastUsedAt  *time.Time         `json:"last_used_at"`
	ExpiresAt   *time.Time         `json:"expires_at"`
	RevokedAt   *time.Time         `json:"revoked_at"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`

	User      *User      `json:"user,omitzero" model:"belongs_to"`
	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

type Ability string

const (
	TemplatesRead  Ability = "templates:read"
	TemplatesWrite Ability = "templates:write"
)

// IssueAccessToken creates a token and returns its plaintext with it. Only the hash is stored, so the plaintext is
// shown once.
func IssueAccessToken(ctx context.Context, user *User, name string, workspace *Workspace, abilities []Ability) (PersonalAccessToken, string, error) {
	publicID := strings.ToLower(str.Random(12))
	secret := str.Random(32)
	plaintext := tokenPrefix + publicID + "_" + secret

	token := PersonalAccessToken{
		UserID:    user.ID,
		Name:      name,
		PublicID:  publicID,
		TokenHash: HashToken(plaintext),
		Hint:      secret[len(secret)-4:],
		Abilities: db.JSON[[]Ability]{V: abilities},
	}
	if workspace != nil {
		token.WorkspaceID = &workspace.ID
	}

	return token, plaintext, model.Create(ctx, &token)
}

// ActiveAccessToken finds the unrevoked, unexpired token a plaintext belongs to.
func ActiveAccessToken(ctx context.Context, plaintext string) (PersonalAccessToken, error) {
	if !strings.HasPrefix(plaintext, tokenPrefix) {
		return PersonalAccessToken{}, &db.NotFoundError{Table: "personal_access_tokens"}
	}

	return model.Query[PersonalAccessToken]().
		WhereEq("token_hash", HashToken(plaintext)).
		WhereNull("revoked_at").
		WhereGroup(func(q *model.Builder[PersonalAccessToken]) *model.Builder[PersonalAccessToken] {
			return q.WhereNull("expires_at").OrWhereGt("expires_at", date.Now(ctx))
		}).
		First(ctx)
}

func (t *PersonalAccessToken) Can(ability Ability) bool {
	return slices.Contains(t.Abilities.V, ability)
}

// McpCall is one tool call an AI harness made, for the activity feed next to the template.
type McpCall struct {
	ID                    uuid.UUID  `json:"id"`
	WorkspaceID           *uuid.UUID `json:"workspace_id"`
	PersonalAccessTokenID uuid.UUID  `json:"personal_access_token_id"`
	Tool                  string     `json:"tool"`
	Summary               string     `json:"summary"`
	CreatedAt             time.Time  `json:"created_at"`
}

func RecordMcpCall(ctx context.Context, token *PersonalAccessToken, workspace *Workspace, tool, summary string) error {
	call := McpCall{PersonalAccessTokenID: token.ID, Tool: tool, Summary: summary}
	if workspace != nil {
		call.WorkspaceID = &workspace.ID
	}

	return model.Create(ctx, &call)
}

func PruneMcpCalls(ctx context.Context) error {
	_, err := model.Query[McpCall]().Where("created_at", "<", date.Now(ctx).Add(-30*24*time.Hour)).Delete(ctx)

	return err
}
