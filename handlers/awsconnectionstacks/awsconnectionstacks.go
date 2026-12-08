// Package awsconnectionstacks records that a customer opened the console link, so the connection waits for their
// CloudFormation stack to report its role.
package awsconnectionstacks

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/awsconnections"
	"app/models"
	"app/onboarding"
)

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	setup, err := onboarding.OfServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if setup == nil {
		return web.Abort(http.StatusNotFound)
	}

	existing, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	externalID := awsconnections.ExternalID(r, &workspace, existing)
	form := awsconnections.SaveConnection{Method: models.AssumeRole}
	_, err = db.TransactionValue(r, func(ctx context.Context) (models.AwsConnection, error) {
		return awsconnections.Save(ctx, &workspace, form, externalID)
	})
	if err != nil {
		return web.Fail(err)
	}
	awsconnections.ForgetExternalID(r, &workspace)

	return web.RedirectRoute("aws-connections.create", "workspace", workspace.Slug)
}
