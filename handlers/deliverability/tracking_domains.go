package deliverability

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/onboarding"
	"app/services"
	"app/tracking"
)

type trackingSettings struct {
	Domain *models.TrackingDomain `json:"domain"`
	// Suggested is the host offered to a region that has none.
	Suggested string `json:"suggested"`
	// PermissionsURL gives the role what a tracking domain takes, once AWS refused a step for the lack of it.
	PermissionsURL *string `json:"permissions_url"`
}

// trackingOf is nil when this installation doesn't offer tracking domains, or the region has no domain to put one under.
func trackingOf(ctx context.Context, region *models.ConnectionRegion) (*trackingSettings, error) {
	if !services.From(ctx).Sesame.TrackingDomains {
		return nil, nil
	}
	domains, err := tracking.Domains(ctx, region)
	if err != nil || len(domains) == 0 {
		return nil, err
	}
	settings := &trackingSettings{Suggested: "links." + domains[0]}
	if settings.Domain, err = tracking.Of(ctx, region); err != nil || settings.Domain == nil {
		return settings, err
	}
	settings.Suggested = settings.Domain.Host
	if settings.Domain.Error != nil {
		connection, err := models.ConnectionOf(ctx, &models.Workspace{ID: region.WorkspaceID})
		if err != nil {
			return nil, err
		}
		if settings.PermissionsURL, err = onboarding.StackUpdateURL(ctx, connection); err != nil {
			return nil, err
		}
	}

	return settings, nil
}

// TrackingDomain is the customer's own domain for a region's tracked links.
type TrackingDomain struct{}

type TrackingHost struct {
	Host string `json:"host"`
}

func (f *TrackingHost) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Host, rule.Required, rule.Max(64), rule.Regex(`\A([A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z]{2,}\z`)))
}

func (TrackingDomain) Store(r *web.Request) *web.Response {
	region, _, refusal := trackingRegion(r)
	if refusal != nil {
		return refusal
	}
	form, err := r.Validate[TrackingHost]()
	if err != nil {
		return web.Fail(err)
	}
	host := strings.ToLower(form.Host)
	usable, err := tracking.CanUse(r, &region, host)
	if err != nil {
		return web.Fail(err)
	}
	if !usable {
		return web.Invalid("host", "Use a name under one of your verified domains, such as links.acme.com.")
	}
	if err := tracking.Start(r, &region, host); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Update looks again right away.
func (TrackingDomain) Update(r *web.Request) *web.Response {
	_, domain, refusal := trackingRegion(r)
	if refusal != nil {
		return refusal
	}
	if domain == nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := tracking.Advance(r, domain); err != nil {
		return web.Fail(err)
	}
	if domain.Status == models.TrackingOn {
		inertia.Flash(r, "toast", "New emails now use "+domain.Host+".")
	} else {
		inertia.Flash(r, "toast", "Not there yet. DNS changes can take a while to show.")
	}

	return web.Back()
}

func (TrackingDomain) Destroy(r *web.Request) *web.Response {
	_, domain, refusal := trackingRegion(r)
	if refusal != nil {
		return refusal
	}
	if domain == nil {
		return web.Back()
	}
	if err := tracking.Stop(r, domain); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func trackingRegion(r *web.Request) (models.ConnectionRegion, *models.TrackingDomain, *web.Response) {
	if !services.From(r).Sesame.TrackingDomains {
		return models.ConnectionRegion{}, nil, web.Abort(http.StatusNotFound)
	}
	_, region, refusal := changeRegion(r)
	if refusal != nil {
		return region, nil, refusal
	}
	domain, err := tracking.Of(r, &region)
	if err != nil {
		return region, nil, web.Fail(err)
	}

	return region, domain, nil
}
