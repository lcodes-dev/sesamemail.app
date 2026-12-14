package awsconnections

import (
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
	"app/services"
)

// Regions turns on another SES region of the connected account. It starts in the sandbox until
// AWS grants production access.
type Regions struct{}

func (Regions) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form struct {
		Region string `json:"region"`
	}
	if err := r.ValidateInto(&form, rule.Field(&form.Region, rule.Required)); err != nil {
		return web.Fail(err)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	switch {
	case err != nil:
		return web.Fail(err)
	case connection == nil:
		return web.Invalid("region", "Connect your AWS account first.")
	case !slices.Contains(services.From(r).Sesame.OfferedRegions(), form.Region):
		return web.Invalid("region", "Sesame doesn't send from "+form.Region+".")
	}
	regions, err := connection.RegionNames(r)
	if err != nil {
		return web.Fail(err)
	}
	if slices.Contains(regions, form.Region) {
		return web.Invalid("region", form.Region+" is already enabled.")
	}

	if err := actions.EnableRegion(r, connection, form.Region); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Enabling "+form.Region+"…")

	return web.Back()
}
