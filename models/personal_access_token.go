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

const (
	tokenPrefix   = "ssm_pat_"
	refreshPrefix = "ssm_rt_"

	// AccessLifetime keeps an AI app's access token short-lived; its refresh token keeps it signed in.
	AccessLifetime = time.Hour
	// refreshLifetime is how long an AI app may go unused before it has to sign in again.
	refreshLifetime = 30 * 24 * time.Hour
)

// PersonalAccessToken lets an AI harness act for a user over MCP, optionally in one workspace only.
type PersonalAccessToken struct {
	ID               uuid.UUID          `json:"id"`
	UserID           uuid.UUID          `json:"user_id"`
	WorkspaceID      *uuid.UUID         `json:"workspace_id"`
	Name             string             `json:"name"`
	PublicID         string             `json:"public_id"`
	TokenHash        string             `json:"-"`
	Hint             string             `json:"hint"`
	Abilities        db.JSON[[]Ability] `json:"abilities"`
	LastUsedAt       *time.Time         `json:"last_used_at"`
	ExpiresAt        *time.Time         `json:"expires_at"`
	RevokedAt        *time.Time         `json:"revoked_at"`
	OauthClientID    *uuid.UUID         `json:"oauth_client_id"`
	RefreshTokenHash *string            `json:"-"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`

	User        *User        `json:"user,omitzero" model:"belongs_to"`
	Workspace   *Workspace   `json:"workspace,omitzero" model:"belongs_to"`
	OauthClient *OauthClient `json:"oauth_client,omitzero" model:"belongs_to"`
}

type Ability string

const (
	TemplatesRead  Ability = "templates:read"
	TemplatesWrite Ability = "templates:write"
)

// IssueAccessToken creates a token and returns its plaintext with it. Only the hash is stored, so the plaintext is
// shown once.
func IssueAccessToken(ctx context.Context, user *User, name string, workspace *Workspace, abilities []Ability) (PersonalAccessToken, string, error) {
	token, plaintext := newAccessToken(user.ID, name, abilities)
	if workspace != nil {
		token.WorkspaceID = &workspace.ID
	}

	return token, plaintext, model.Create(ctx, &token)
}

// ConnectApp signs an AI app in to one workspace, returning its access and refresh tokens.
func ConnectApp(ctx context.Context, userID uuid.UUID, client *OauthClient, workspaceID uuid.UUID) (access, refresh string, err error) {
	token, access := newAccessToken(userID, client.Name, []Ability{TemplatesRead, TemplatesWrite})
	refresh = refreshPrefix + str.Random(40)
	refreshHash, expiresAt := HashToken(refresh), date.Now(ctx).Add(AccessLifetime)
	token.WorkspaceID, token.OauthClientID, token.RefreshTokenHash, token.ExpiresAt = &workspaceID, &client.ID, &refreshHash, &expiresAt

	return access, refresh, model.Create(ctx, &token)
}

// RotateRefreshToken trades a refresh token for new tokens, once. A refresh token used twice has leaked, so that
// signs the app out. ok is false when the refresh token doesn't work.
func RotateRefreshToken(ctx context.Context, client *OauthClient, plaintext string) (access, refresh string, ok bool, err error) {
	token, err := model.Query[PersonalAccessToken]().
		WhereEq("refresh_token_hash", HashToken(plaintext)).
		WhereEq("oauth_client_id", client.ID).
		First(ctx)
	if db.IsNotFound(err) {
		return "", "", false, nil
	} else if err != nil {
		return "", "", false, err
	}
	if token.RevokedAt != nil {
		_, err := DisconnectApp(ctx, token.UserID, client)
		return "", "", false, err
	}
	if token.WorkspaceID == nil || token.CreatedAt.Add(refreshLifetime).Before(date.Now(ctx)) {
		return "", "", false, nil
	}
	if err := model.Update(ctx, &token, db.Values{"revoked_at": date.Now(ctx)}); err != nil {
		return "", "", false, err
	}
	access, refresh, err = ConnectApp(ctx, token.UserID, client, *token.WorkspaceID)

	return access, refresh, err == nil, err
}

// DisconnectApp signs the app out of every workspace the user connected it to.
func DisconnectApp(ctx context.Context, userID uuid.UUID, client *OauthClient) (int64, error) {
	return model.Query[PersonalAccessToken]().
		WhereEq("user_id", userID).
		WhereEq("oauth_client_id", client.ID).
		WhereNull("revoked_at").
		Update(ctx, db.Values{"revoked_at": date.Now(ctx)})
}

func newAccessToken(userID uuid.UUID, name string, abilities []Ability) (PersonalAccessToken, string) {
	publicID := strings.ToLower(str.Random(12))
	secret := str.Random(32)
	plaintext := tokenPrefix + publicID + "_" + secret

	return PersonalAccessToken{
		UserID:    userID,
		Name:      name,
		PublicID:  publicID,
		TokenHash: HashToken(plaintext),
		Hint:      secret[len(secret)-4:],
		Abilities: db.JSON[[]Ability]{V: abilities},
	}, plaintext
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

// AIConnectionsOf is one row per AI app and person signed in to the workspace, from its newest token.
func AIConnectionsOf(ctx context.Context, workspace *Workspace, user *User) ([]map[string]any, error) {
	tokens, err := model.Query[PersonalAccessToken]().
		WhereEq("workspace_id", workspace.ID).
		WhereNotNull("oauth_client_id").
		WhereNull("revoked_at").
		With("oauth_client", "user").
		Latest("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	type key struct{ user, client uuid.UUID }
	connections := []map[string]any{}
	seen := map[key]bool{}
	for _, token := range tokens {
		if token.OauthClient == nil {
			continue
		}
		k := key{token.UserID, token.OauthClient.ID}
		if seen[k] {
			continue
		}
		seen[k] = true
		lastUsed := token.CreatedAt
		if token.LastUsedAt != nil {
			lastUsed = *token.LastUsedAt
		}
		connections = append(connections, map[string]any{
			"id":           token.OauthClient.ID,
			"name":         token.OauthClient.Name,
			"connected_by": token.User.Name,
			"mine":         token.UserID == user.ID,
			"can_write":    token.Can(TemplatesWrite),
			"last_used_at": lastUsed,
		})
	}

	return connections, nil
}
