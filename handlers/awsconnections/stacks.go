package awsconnections

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
	"app/onboarding"
)

// Stacks records that a customer opened the console link, so the connection waits for their
// CloudFormation stack to report its role, and starts over when a stack failed.
type Stacks struct{}

// Store records the opened link. The stack's region becomes the workspace's home region, so it's the first one
// Sesame sends from.
func (Stacks) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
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
	var form struct {
		Region string `json:"region"`
	}
	if err := r.ValidateInto(&form, rule.Field(&form.Region, rule.Required)); err != nil {
		return web.Fail(err)
	}
	if !setup.Offers(form.Region) {
		return web.Fail(actions.Invalid("region", "Sesame doesn't send from "+form.Region+"."))
	}

	existing, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	externalID := externalIDFor(r, &workspace, existing)
	if _, err := actions.LaunchAwsStack(r, &workspace, form.Region, externalID); err != nil {
		return web.Fail(err)
	}
	forgetExternalID(r, &workspace)

	return web.RedirectRoute("aws-connections.create", "workspace", &workspace)
}

// Destroy starts over after a stack failed: the page goes back to picking a region, and a new external ID makes a
// new link with a new stack name, turning away whatever the old stack might still report. A connection that never
// reached an account is simply dropped; one that did keeps its regions and identities.
func (Stacks) Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}

	forgetExternalID(r, &workspace)
	if err := actions.StartOverAwsStack(r, &workspace); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("aws-connections.create", "workspace", &workspace)
}
