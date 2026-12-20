package identities

import (
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/aws"
	"app/models"
	"app/services"
)

// DNSSetups is "Connect Cloudflare": a fresh Domain Connect link, made at the click because AWS doesn't say how
// long one lasts. The drawer opens it in a new tab, and the run checks at once so the records show up quickly.
type DNSSetups struct{}

func (DNSSetups) Store(r *web.Request) *web.Response {
	_, identity, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if identity.DnsProvider == nil || identity.Status == models.IdentityVerified {
		return web.Invalid("dns_setup", "This domain can’t be set up automatically. Add the records below.")
	}
	provider := *identity.DnsProvider
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}

	setup, err := driver.DnsSetup(r, identity.Target(), identity.Name)
	if _, denied := errors.AsType[*aws.AccessDenied](err); denied {
		return web.Invalid("dns_setup", "Sesame’s AWS role needs updated permissions for this. Update them, or add the records below.")
	}
	if errors.Is(err, aws.ErrDnsSetupUnsupported) {
		if err := model.Update(r, &identity, db.Values{"dns_provider": nil}); err != nil {
			return web.Fail(err)
		}
		return web.Invalid("dns_setup", provider+" can’t add these records automatically anymore. Add them below.")
	}
	if err != nil {
		return web.Invalid("dns_setup", "Couldn’t reach "+provider+". Try again, or add the records below.")
	}

	if err := model.Update(r, &identity, db.Values{"dns_setup_started_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	if _, err := check(r, &identity); err != nil {
		return web.Fail(err)
	}
	if setup.URL == "" {
		inertia.Flash(r, "toast", "The records are already there. Checking DNS…")
	} else {
		inertia.Flash(r, "dns_setup_url", setup.URL)
	}

	return web.Back()
}
