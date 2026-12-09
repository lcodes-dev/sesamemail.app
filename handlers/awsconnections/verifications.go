package awsconnections

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Verifications tests a saved AWS connection again.
type Verifications struct{}

func (Verifications) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	connection, err := model.Related[models.AwsConnection](&workspace, "aws_connection").FromRoute(r, "aws_connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}

	show := web.RedirectRoute("aws-connections.show", "workspace", workspace.Slug, "aws_connection", connection.ID)
	if connection.Status == models.ConnectionPending {
		return show
	}

	regions, err := connection.RegionNames(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &connection, db.Values{"status": models.ConnectionPending, "last_error": nil}); err != nil {
		return web.Fail(err)
	}
	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &models.CurrentUser(r).ID,
		Action:      "aws_connection.retested",
		WorkspaceID: &workspace.ID,
		TargetType:  "aws_connection",
		TargetID:    connection.ID.String(),
		IP:          r.IP(),
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ConnectAws(r, &connection, regions); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Testing the connection again…")

	return show
}
