package mcp

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/mcp/oauth"
	"app/models"
)

// Panel is what the Edit with AI panel shows: the address to add, the AI app the user connected to this workspace,
// and what AI apps did here lately.
func Panel(ctx context.Context, user *models.User, workspace *models.Workspace) (map[string]any, error) {
	var connected *string
	token, err := model.Related[models.PersonalAccessToken](user, "personal_access_tokens").
		WhereEq("workspace_id", workspace.ID).
		WhereNotNull("oauth_client_id").
		WhereNull("revoked_at").
		With("oauth_client").
		Latest("created_at").
		First(ctx)
	if err == nil && token.OauthClient != nil {
		connected = &token.OauthClient.Name
	} else if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	calls, err := model.Related[models.McpCall](workspace, "mcp_calls").Latest("created_at").Limit(8).Get(ctx)
	if err != nil {
		return nil, err
	}
	activity := make([]map[string]any, len(calls))
	for i, call := range calls {
		activity[i] = map[string]any{"id": call.ID, "tool": call.Tool, "summary": call.Summary, "created_at": call.CreatedAt}
	}

	return map[string]any{
		"mcp_url":   oauth.Resource(ctx),
		"reachable": public(oauth.Issuer(ctx)),
		"connected": connected,
		"activity":  activity,
	}, nil
}

// public reports whether the address is public https: the Claude app connects from Anthropic's cloud.
func public(issuer string) bool {
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Scheme != "https" {
		return false
	}
	host := parsed.Hostname()

	return host != "" && host != "localhost" && !strings.HasPrefix(host, "127.") && !strings.Contains(host, ":") &&
		!strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".test") && !strings.HasSuffix(host, ".local")
}
