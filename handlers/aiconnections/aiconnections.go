// Package aiconnections disconnects an AI app signed in to a workspace.
package aiconnections

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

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
