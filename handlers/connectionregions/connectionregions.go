// Package connectionregions turns on another SES region of the connected account. It starts in the sandbox until
// AWS grants production access.
package connectionregions

import (
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/awsconnections"
	"app/handlers/settings"
	"app/models"
	"app/services"
)

type EnableRegion struct {
	Region string `json:"region"`
}

func (f *EnableRegion) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Region, rule.Required))
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[EnableRegion]()
	if err != nil {
		return web.Fail(err)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	switch {
	case err != nil:
		return web.Fail(err)
	case connection == nil:
		return web.Fail(actions.Invalid("region", "Connect your AWS account first."))
	case !slices.Contains(services.From(r).Sesame.OfferedRegions(), form.Region):
		return web.Fail(actions.Invalid("region", "Sesame doesn't send from "+form.Region+"."))
	}
	enabled, err := connection.SortedRegions(r)
	if err != nil {
		return web.Fail(err)
	}
	regions := make([]string, len(enabled))
	for i, region := range enabled {
		regions[i] = region.Region
	}
	if slices.Contains(regions, form.Region) {
		return web.Fail(actions.Invalid("region", form.Region+" is already enabled."))
	}

	if err := awsconnections.Connect(r, &workspace, connection, append(regions, form.Region), false); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Enabling "+form.Region+"…")

	return settings.Redirect(&workspace)
}
