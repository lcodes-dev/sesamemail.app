package models

import (
	"context"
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

// PersonalAccessToken lets an AI app signed in over OAuth act for a user over MCP, in one workspace.
type PersonalAccessToken struct {
	ID               uuid.UUID  `json:"id"`
	UserID           uuid.UUID  `json:"user_id"`
	WorkspaceID      uuid.UUID  `json:"workspace_id"`
	Name             string     `json:"name"`
	PublicID         string     `json:"public_id"`
	TokenHash        string     `json:"-"`
	Hint             string     `json:"hint"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	ExpiresAt        *time.Time `json:"expires_at"`
	RevokedAt        *time.Time `json:"revoked_at"`
	OauthClientID    uuid.UUID  `json:"oauth_client_id"`
	RefreshTokenHash *string    `json:"-"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	User        *User        `json:"user,omitzero" model:"belongs_to"`
	Workspace   *Workspace   `json:"workspace,omitzero" model:"belongs_to"`
	OauthClient *OauthClient `json:"oauth_client,omitzero" model:"belongs_to"`
}

func (t PersonalAccessToken) AuthIdentifier() string    { return t.ID.String() }
func (t PersonalAccessToken) AuthPassword() string      { return "" }
func (t PersonalAccessToken) AuthRememberToken() string { return "" }

// ConnectApp signs an AI app in to one workspace, returning its access and refresh tokens.
func ConnectApp(ctx context.Context, userID uuid.UUID, client *OauthClient, workspaceID uuid.UUID) (access, refresh string, err error) {
	publicID, secret := strings.ToLower(str.Random(12)), str.Random(32)
	access = tokenPrefix + publicID + "_" + secret
	refresh = refreshPrefix + str.Random(40)
	refreshHash, expiresAt := HashToken(refresh), date.Now(ctx).Add(AccessLifetime)
	token := PersonalAccessToken{
		UserID:           userID,
		WorkspaceID:      workspaceID,
		Name:             client.Name,
		PublicID:         publicID,
		TokenHash:        HashToken(access),
		Hint:             secret[len(secret)-4:],
		ExpiresAt:        &expiresAt,
		OauthClientID:    client.ID,
		RefreshTokenHash: &refreshHash,
	}

	return access, refresh, model.Create(ctx, &token)
}

// RotateRefreshToken trades a refresh token for new tokens, once. A refresh token used twice has leaked, so that
// signs the app out. ok is false when the refresh token doesn't work.
func RotateRefreshToken(ctx context.Context, client *OauthClient, plaintext string) (access, refresh string, ok bool, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		token, err := model.Query[PersonalAccessToken]().
			WhereEq("refresh_token_hash", HashToken(plaintext)).
			WhereEq("oauth_client_id", client.ID).
			LockForNoKeyUpdate().
			First(ctx)
		if db.IsNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}
		if token.RevokedAt != nil {
			_, err := DisconnectApp(ctx, token.UserID, client)
			return err
		}
		if token.CreatedAt.Add(refreshLifetime).Before(date.Now(ctx)) {
			return nil
		}
		if err := model.Update(ctx, &token, db.Values{"revoked_at": date.Now(ctx)}); err != nil {
			return err
		}
		access, refresh, err = ConnectApp(ctx, token.UserID, client, token.WorkspaceID)
		ok = err == nil

		return err
	})

	return access, refresh, ok, err
}

// DisconnectApp signs the app out of every workspace the user connected it to.
func DisconnectApp(ctx context.Context, userID uuid.UUID, client *OauthClient) (int64, error) {
	return model.Query[PersonalAccessToken]().
		WhereEq("user_id", userID).
		WhereEq("oauth_client_id", client.ID).
		WhereNull("revoked_at").
		Update(ctx, db.Values{"revoked_at": date.Now(ctx)})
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

// AIConnection is one AI app and person currently signed in to a workspace.
type AIConnection struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	ConnectedBy string    `json:"connected_by"`
	Mine        bool      `json:"mine"`
	LastUsedAt  time.Time `json:"last_used_at"`
}

// AIConnectionsOf is one row per AI app and person signed in to the workspace, from its newest token.
func AIConnectionsOf(ctx context.Context, workspace *Workspace, user *User) ([]AIConnection, error) {
	tokens, err := model.Query[PersonalAccessToken]().
		WhereEq("workspace_id", workspace.ID).
		WhereNull("revoked_at").
		With("oauth_client", "user").
		Latest("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	type key struct{ user, client uuid.UUID }
	connections := []AIConnection{}
	seen := map[key]bool{}
	for _, token := range tokens {
		if token.OauthClient == nil || token.User == nil {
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
		connections = append(connections, AIConnection{
			ID:          token.OauthClient.ID,
			Name:        token.OauthClient.Name,
			ConnectedBy: token.User.Name,
			Mine:        token.UserID == user.ID,
			LastUsedAt:  lastUsed,
		})
	}

	return connections, nil
}
