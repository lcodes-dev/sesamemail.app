// Package aiconnections lists the AI apps signed in to a workspace and disconnects them.
package aiconnections

import (
	"context"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/models"
)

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

	return web.RedirectRoute("developers.show", "workspace", workspace.Slug)
}

// Connections is one row per AI app and person signed in to the workspace, from its newest token.
func Connections(ctx context.Context, workspace *models.Workspace, user *models.User) ([]map[string]any, error) {
	tokens, err := model.Query[models.PersonalAccessToken]().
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
			"can_write":    token.Can(models.TemplatesWrite),
			"last_used_at": lastUsed,
		})
	}

	return connections, nil
}
