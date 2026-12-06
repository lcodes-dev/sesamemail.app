// Package aiconnections lists the AI apps a person signed in to Sesame and disconnects them.
package aiconnections

import (
	"context"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/mcp"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	connections, err := ConnectionsOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	ai, err := mcp.Panel(r, user, &workspace)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("ai_connections/Index", inertia.Props{"connections": connections, "ai": ai})
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.OauthClient](r, "ai_connection")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	revoked, err := models.DisconnectApp(r, user.ID, &client)
	if err != nil {
		return web.Fail(err)
	}
	if revoked == 0 {
		return web.Abort(http.StatusNotFound)
	}
	_, err = models.Audit{
		ActorType:  models.ActorUser,
		ActorID:    &user.ID,
		Action:     "ai_connection.revoked",
		TargetType: "oauth_client",
		TargetID:   client.ID.String(),
		Summary:    map[string]any{"name": client.Name},
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", client.Name+" was disconnected.")

	return web.RedirectRoute("ai-connections.index", "workspace", workspace.Slug)
}

// ConnectionsOf is one row per app the user signed in to Sesame, from its newest token.
func ConnectionsOf(ctx context.Context, user *models.User) ([]map[string]any, error) {
	tokens, err := model.Related[models.PersonalAccessToken](user, "personal_access_tokens").
		WhereNotNull("oauth_client_id").
		WhereNull("revoked_at").
		With("oauth_client", "workspace").
		Latest("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	connections := []map[string]any{}
	seen := map[uuid.UUID]bool{}
	for _, token := range tokens {
		if token.OauthClient == nil || seen[token.OauthClient.ID] {
			continue
		}
		seen[token.OauthClient.ID] = true
		lastUsed := token.CreatedAt
		if token.LastUsedAt != nil {
			lastUsed = *token.LastUsedAt
		}
		var workspace *string
		if token.Workspace != nil {
			workspace = &token.Workspace.Name
		}
		connections = append(connections, map[string]any{
			"id":           token.OauthClient.ID,
			"name":         token.OauthClient.Name,
			"host":         token.OauthClient.Host(),
			"workspace":    workspace,
			"last_used_at": lastUsed,
		})
	}

	return connections, nil
}
