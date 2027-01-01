package settings

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
	"app/onboarding"
	"app/services"
	"app/ses/ingest"
)

// sendingIdentity is an address or domain, for the regions it sends from.
type sendingIdentity struct {
	ID     uuid.UUID             `json:"id"`
	Name   string                `json:"name"`
	Kind   models.IdentityKind   `json:"kind"`
	Region string                `json:"region"`
	Status models.IdentityStatus `json:"status"`
}

// awsQuery names the region a production access request is being prepared for and whether to refresh region probes.
type awsQuery struct {
	Readiness    string `json:"readiness"`
	ProbeRefresh string `json:"probe_refresh"`
}

// AWS shows the details of a workspace's AWS connection and what each of its regions can do.
type AWS struct{}

func (AWS) Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	regions := []models.ConnectionRegion{}
	var externalID *string
	if connection != nil {
		if connection.ExternalID != nil {
			externalID = &connection.ExternalID.Value
		}
		if regions, err = connection.SortedRegions(r); err != nil {
			return web.Fail(err)
		}
	}

	updatePermissionsURL, err := onboarding.UpdatePermissionsURL(r, connection)
	if err != nil {
		return web.Fail(err)
	}

	draft, err := actions.DraftProductionAccess(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	identities, err := model.Related[models.Identity](&workspace, "identities").WhereEq("receiving", false).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	sending := make([]sendingIdentity, len(identities))
	for i, identity := range identities {
		sending[i] = sendingIdentity{identity.ID, identity.Name, identity.Kind, identity.Region, identity.Status}
	}

	available := actions.RegionsNotConnected(r, regions)

	return inertia.Render("settings/Aws", inertia.Props{
		"draft":                  draft,
		"identities":             sending,
		"connection":             connection,
		"external_id":            externalID,
		"update_permissions_url": updatePermissionsURL,
		"regions":                regions,
		"available":              available,
		"ingest":                 ingest.HealthForConnection(connection, regions),
		// The checks look up DNS and load the website, so they run only when a request is being prepared.
		"readiness": inertia.Optional(func(ctx context.Context) ([]actions.ReadinessCheck, error) {
			query, err := r.Query[awsQuery]()
			if err != nil {
				return nil, err
			}
			for i := range regions {
				if regions[i].Region == query.Readiness {
					return actions.ProductionAccessReadiness(ctx, &workspace, &regions[i])
				}
			}

			return nil, nil
		}),
		// The probes call SES in every offered region, so they run only when the enable drawer asks for them.
		"region_probes": inertia.Optional(func(ctx context.Context) ([]actions.RegionProbe, error) {
			if connection == nil || len(available) == 0 {
				return nil, nil
			}
			query, err := r.Query[awsQuery]()
			if err != nil {
				return nil, err
			}

			return actions.ProbeAvailableRegions(ctx, connection, available, query.ProbeRefresh == "1")
		}),
		"drops": inertia.Lazy(func(ctx context.Context) (any, error) {
			if services.From(ctx).Sesame.SaasEnabled {
				return nil, nil
			}

			return models.DropsInTheLastWeek(ctx)
		}),
	})
}
