// Package awsconnectionstacks records that a customer opened the console link, so the connection waits for their
// CloudFormation stack to report its role, and starts over when a stack failed.
package awsconnectionstacks

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/awsconnections"
	"app/models"
	"app/onboarding"
)

// LaunchStack names the region the customer sends from, where the stack goes.
type LaunchStack struct {
	Region string `json:"region"`
}

func (f *LaunchStack) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Region, rule.Required))
}

// Store records the opened link. The stack's region becomes the workspace's home region, so it's the first one
// Sesame sends from.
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
	form, err := r.Validate[LaunchStack]()
	if err != nil {
		return web.Fail(err)
	}
	if !setup.Offers(form.Region) {
		return web.Fail(actions.Invalid("region", "Sesame doesn't send from "+form.Region+"."))
	}

	existing, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	externalID := awsconnections.ExternalID(r, &workspace, existing)
	connection := awsconnections.SaveConnection{Method: models.AssumeRole}
	_, err = db.TransactionValue(r, func(ctx context.Context) (models.AwsConnection, error) {
		if err := model.Update(ctx, &workspace, db.Values{"home_region": form.Region}); err != nil {
			return models.AwsConnection{}, err
		}
		return awsconnections.Save(ctx, &workspace, connection, externalID)
	})
	if err != nil {
		return web.Fail(err)
	}
	awsconnections.ForgetExternalID(r, &workspace)

	return web.RedirectRoute("aws-connections.create", "workspace", workspace.Slug)
}

// Destroy starts over after a stack failed: a new external ID makes a new link with a new stack name, and turns
// away whatever the old stack might still report.
func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}

	awsconnections.ForgetExternalID(r, &workspace)
	existing, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if existing != nil && existing.AwaitingStack() {
		externalID := models.NewExternalID()
		err := model.Update(r, existing, db.Values{
			"external_id":        crypt.NewEncrypted(externalID),
			"external_id_digest": models.ExternalIDDigest(externalID),
		})
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("aws-connections.create", "workspace", workspace.Slug)
}
