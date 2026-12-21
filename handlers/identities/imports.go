package identities

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/aws"
	"app/models"
	"app/onboarding"
	"app/services"
)

// Imports lists the identities already in the connected account that Sesame could import.
// Importing one never changes it in AWS.
type Imports struct{}

type regionIdentities struct {
	Region string `json:"region"`
	// Identities are what's in SES that Sesame doesn't manage yet.
	Identities []importableIdentity `json:"identities"`
	Error      *string              `json:"error"`
}

type importableIdentity struct {
	aws.ListedIdentity
	// Receiving marks an in. sub-domain, usually another Sesame's: it's listed so the account makes sense, but
	// never imported.
	Receiving bool `json:"receiving"`
}

func (Imports) Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if connection == nil {
		return web.Abort(http.StatusNotFound)
	}

	return inertia.Render("identities/Import", inertia.Props{
		"regions": inertia.Lazy(func(ctx context.Context) ([]regionIdentities, error) {
			driver, err := services.From(ctx).AWS()
			if err != nil {
				return nil, err
			}
			names, err := workspace.Regions().WhereEq("wiring_status", models.WiringReady).OrderBy("region").Pluck[string](ctx, "region")
			if err != nil {
				return nil, err
			}
			regions := make([]regionIdentities, 0, len(names))
			for _, region := range names {
				listed, err := importable(ctx, driver, connection, region)
				if err != nil {
					return nil, err
				}
				regions = append(regions, listed)
			}

			return regions, nil
		}),
		"update_permissions_url": inertia.Lazy(func(ctx context.Context) (*string, error) {
			return onboarding.UpdatePermissionsURL(ctx, connection)
		}),
	})
}

func importable(ctx context.Context, driver aws.Driver, connection *models.AwsConnection, region string) (regionIdentities, error) {
	listed, err := driver.EmailIdentities(ctx, connection.Target(region))
	if _, ok := errors.AsType[*aws.AccessDenied](err); ok {
		message := "Sesame isn't allowed to list identities yet. Update its permissions first."
		return regionIdentities{Region: region, Identities: []importableIdentity{}, Error: &message}, nil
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

	identities := []importableIdentity{}
	for _, identity := range listed {
		if !slices.Contains(managed, identity.Name) {
			receiving := !strings.Contains(identity.Name, "@") && models.IsReceivingSubDomain(identity.Name)
			identities = append(identities, importableIdentity{ListedIdentity: identity, Receiving: receiving})
		}
	}

	return regionIdentities{Region: region, Identities: identities}, nil
}
