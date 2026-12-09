// Package identityimports lists the identities already in the connected account that Sesame could import.
// Importing one never changes it in AWS.
package identityimports

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/aws"
	"app/internal/onboarding"
	"app/models"
	"app/services"
)

type regionIdentities struct {
	Region string `json:"region"`
	// Identities are what's in SES that Sesame doesn't manage yet.
	Identities []aws.ListedIdentity `json:"identities"`
	Error      *string              `json:"error"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if connection == nil {
		return web.Abort(http.StatusNotFound)
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}

	names, err := workspace.Regions().WhereEq("wiring_status", models.WiringReady).OrderBy("region").Pluck[string](r, "region")
	if err != nil {
		return web.Fail(err)
	}
	regions := []regionIdentities{}
	for _, region := range names {
		listed, err := importable(r, driver, connection, region)
		if err != nil {
			return web.Fail(err)
		}
		regions = append(regions, listed)
	}

	var updatePermissionsURL *string
	setup, err := onboarding.OfServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if setup != nil {
		if url := setup.UpdatePermissionsURL(connection); url != "" {
			updatePermissionsURL = &url
		}
	}

	return inertia.Render("identities/Import", inertia.Props{
		"regions":                regions,
		"update_permissions_url": updatePermissionsURL,
	})
}

func importable(ctx context.Context, driver aws.Driver, connection *models.AwsConnection, region string) (regionIdentities, error) {
	listed, err := driver.EmailIdentities(ctx, connection.Target(region))
	var denied *aws.AccessDenied
	if errors.As(err, &denied) {
		message := "Sesame isn't allowed to list identities yet. Update its permissions first."
		return regionIdentities{Region: region, Identities: []aws.ListedIdentity{}, Error: &message}, nil
	}
	if err != nil {
		return regionIdentities{}, err
	}
	managed, err := model.Query[models.Identity]().
		WhereEq("aws_connection_id", connection.ID).
		WhereEq("region", region).
		Pluck[string](ctx, "name")
	if err != nil {
		return regionIdentities{}, err
	}

	identities := slices.DeleteFunc(listed, func(identity aws.ListedIdentity) bool {
		return slices.Contains(managed, identity.Name)
	})

	return regionIdentities{Region: region, Identities: identities}, nil
}
