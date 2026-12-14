package mcp

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/mcp/oauth"
	"app/models"
)

type PanelActivity struct {
	ID        uuid.UUID `json:"id"`
	Tool      string    `json:"tool"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
}

type PanelView struct {
	McpURL    string          `json:"mcp_url"`
	Reachable bool            `json:"reachable"`
	Connected *string         `json:"connected"`
	Activity  []PanelActivity `json:"activity"`
}

// Panel is what the Edit with AI panel shows: the address to add, the AI app the user connected to this workspace,
// and what AI apps did here lately.
func Panel(ctx context.Context, user *models.User, workspace *models.Workspace) (PanelView, error) {
	var connected *string
	token, err := model.Related[models.PersonalAccessToken](user, "personal_access_tokens").
		WhereEq("workspace_id", workspace.ID).
		WhereNull("revoked_at").
		With("oauth_client").
		Latest("created_at").
		First(ctx)
	if err == nil && token.OauthClient != nil {
		connected = &token.OauthClient.Name
	} else if err != nil && !db.IsNotFound(err) {
		return PanelView{}, err
	}
	calls, err := model.Related[models.McpCall](workspace, "mcp_calls").Latest("created_at").Limit(8).Get(ctx)
	if err != nil {
		return PanelView{}, err
	}
	activity := make([]PanelActivity, len(calls))
	for i, call := range calls {
		activity[i] = PanelActivity{ID: call.ID, Tool: call.Tool, Summary: call.Summary, CreatedAt: call.CreatedAt}
	}

	return PanelView{
		McpURL:    oauth.Resource(ctx),
		Reachable: actions.IsPublicHTTPS(oauth.Issuer(ctx)),
		Connected: connected,
		Activity:  activity,
	}, nil
}
