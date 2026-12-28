// Package tracking puts opens and clicks on the customer's own domain: a certificate and a CloudFront distribution in
// their AWS account, in front of the region's tracking servers. Links go through it only once it answers over HTTPS.
package tracking

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"uuid"

	"app/aws"
	"app/models"
	"app/notifications"
	"app/services"
)

const (
	soon = 10 * time.Second
	// giveUpAfter is how long AWS waits for the certificate's record, too.
	giveUpAfter = 72 * time.Hour
	longestWait = 6 * time.Hour
)

// Check moves a tracking domain on, and comes back until it's in use.
type Check struct {
	DomainID uuid.UUID
}

func (Check) JobName() string { return "tracking.check" }

func (Check) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{time.Minute}, Timeout: time.Minute}
}

func (j Check) Handle(ctx context.Context) error {
	domain, err := model.Query[models.TrackingDomain]().WhereEq("id", j.DomainID).First(ctx)
	if db.IsNotFound(err) || err == nil && !waiting(&domain) {
		return nil
	} else if err != nil {
		return err
	}
	if err := Advance(ctx, &domain); err != nil {
		return err
	}
	age := date.Now(ctx).Sub(domain.StartedAt)
	if !waiting(&domain) || age > giveUpAfter {
		return nil
	}
	// The first checks are close together, since AWS names the certificate's record within seconds.
	_, err = queue.Delay(min(max(soon, age/4), longestWait)).Dispatch(ctx, j)

	return err
}

func waiting(domain *models.TrackingDomain) bool {
	return domain.Status == models.TrackingProving || domain.Status == models.TrackingPointing
}

// CanUse says the host is under a domain that's verified in the region, which SES asks for.
func CanUse(ctx context.Context, region *models.ConnectionRegion, host string) (bool, error) {
	domains, err := Domains(ctx, region)

	return slices.ContainsFunc(domains, func(domain string) bool { return strings.HasSuffix(host, "."+domain) }), err
}

func Domains(ctx context.Context, region *models.ConnectionRegion) ([]string, error) {
	return model.Query[models.Identity]().WhereEq("connection_region_id", region.ID).WhereEq("kind", models.DomainIdentity).
		WhereEq("receiving", false).WhereEq("status", models.IdentityVerified).OrderBy("name").Pluck[string](ctx, "name")
}

// Of is the region's tracking domain, or nil.
func Of(ctx context.Context, region *models.ConnectionRegion) (*models.TrackingDomain, error) {
	domain, err := model.Query[models.TrackingDomain]().WhereEq("connection_region_id", region.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &domain, err
}

// Start sets the domain up, or takes up again the one that was turned off: CloudFront allows a host only once.
func Start(ctx context.Context, region *models.ConnectionRegion, host string) error {
	now := date.Now(ctx)
	domain := models.TrackingDomain{
		WorkspaceID: region.WorkspaceID, ConnectionRegionID: region.ID, Host: host, Status: models.TrackingProving, StartedAt: now,
	}
	existing, err := Of(ctx, region)
	if err != nil {
		return err
	}
	if existing != nil && existing.Host == host && existing.Status == models.TrackingOff {
		domain = *existing
		err = model.Update(ctx, &domain, db.Values{"status": models.TrackingPointing, "started_at": now})
	} else {
		err = db.Transaction(ctx, func(ctx context.Context) error {
			if existing != nil {
				if err := model.Delete(ctx, existing); err != nil {
					return err
				}
			}

			return model.Create(ctx, &domain)
		})
	}
	if err != nil {
		return err
	}
	if err := Advance(ctx, &domain); err != nil {
		return err
	}
	_, err = queue.Delay(soon).Dispatch(ctx, Check{DomainID: domain.ID})

	return err
}

// Advance does whatever the domain is ready for. What AWS or DNS still lacks isn't an error: it stays in domain.Error,
// or in the status.
func Advance(ctx context.Context, domain *models.TrackingDomain) error {
	driver, target, region, err := reach(ctx, domain)
	if err != nil {
		return err
	}
	values, err := advance(ctx, driver, target, region, domain)
	if denied, ok := errors.AsType[*aws.AccessDenied](err); ok {
		values["error"] = "Sesame isn't allowed to do this in AWS yet: " + denied.Action + "."
	} else if err != nil {
		slog.WarnContext(ctx, "couldn't set up a tracking domain", "domain", domain.ID, "error", err)
		values["error"] = "AWS didn't take the last step. Sesame tries again on its own."
	}
	values["checked_at"] = date.Now(ctx)

	return model.Update(ctx, domain, values)
}

// advance returns what it found out even when a later step failed, so that nothing is made twice in AWS.
func advance(ctx context.Context, driver aws.Driver, target aws.Target, region *models.ConnectionRegion, domain *models.TrackingDomain) (db.Values, error) {
	values := db.Values{"error": nil}
	if domain.CertificateARN == nil {
		arn, err := driver.RequestCertificate(ctx, target, domain.Host, token(domain))
		if err != nil {
			return values, err
		}
		domain.CertificateARN = &arn
		values["certificate_arn"] = arn
	}
	if domain.DistributionID == nil {
		certificate, err := driver.Certificate(ctx, target, *domain.CertificateARN)
		if err != nil {
			return values, err
		}
		if certificate.Host != "" {
			values["certificate_host"], values["certificate_value"] = certificate.Host, certificate.Value
		}
		if certificate.Failed {
			values["error"] = "AWS gave up waiting for the record. Cancel, then start again."
		}
		if !certificate.Issued {
			return values, nil
		}
		distribution, err := driver.CreateTrackingDistribution(ctx, target, domain.Host, *domain.CertificateARN, token(domain))
		if err != nil {
			return values, err
		}
		values["distribution_id"], values["distribution_host"] = distribution.ID, distribution.Host
		values["status"] = models.TrackingPointing
	}
	answers, err := driver.AnswersTracking(ctx, target, domain.Host)
	if err != nil || !answers {
		return values, err
	}
	if err := use(ctx, driver, target, region, domain.Host); err != nil {
		return values, err
	}
	values["status"] = models.TrackingOn

	return values, nil
}

// token is the same on every try, so AWS returns what the first try made.
func token(domain *models.TrackingDomain) string {
	return strings.ReplaceAll(domain.ID.String(), "-", "")
}

func reach(ctx context.Context, domain *models.TrackingDomain) (aws.Driver, aws.Target, *models.ConnectionRegion, error) {
	region, err := model.Find[models.ConnectionRegion](ctx, domain.ConnectionRegionID)
	if err != nil {
		return nil, aws.Target{}, nil, err
	}
	connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)
	if err != nil {
		return nil, aws.Target{}, nil, err
	}
	driver, err := services.From(ctx).AWS()

	return driver, connection.Target(region.Region), &region, err
}

// use sends the region's tracked links through host, or through Amazon's own domain when it's "".
func use(ctx context.Context, driver aws.Driver, target aws.Target, region *models.ConnectionRegion, host string) error {
	for _, set := range []*string{region.ConfigSet, region.MktgConfigSet} {
		if set == nil {
			continue
		}
		if err := driver.PutTracking(ctx, target, *set, host); err != nil {
			return err
		}
	}

	return nil
}

// Stop goes back to Amazon's links. The distribution stays in the customer's account, since links in emails already
// sent go through it.
func Stop(ctx context.Context, domain *models.TrackingDomain) error {
	driver, target, region, err := reach(ctx, domain)
	if err != nil {
		return err
	}
	if domain.Status == models.TrackingOn {
		if err := use(ctx, driver, target, region, ""); err != nil {
			return err
		}
	}

	if domain.DistributionID == nil {
		return model.Delete(ctx, domain)
	}

	return model.Update(ctx, domain, db.Values{"status": models.TrackingOff})
}

// Watch goes back to Amazon's links when a tracking domain stopped answering, so that no new email has dead links.
func Watch(ctx context.Context) error {
	domains, err := model.Query[models.TrackingDomain]().WhereEq("status", models.TrackingOn).Get(ctx)
	if err != nil {
		return err
	}
	for i := range domains {
		if err := watch(ctx, &domains[i]); err != nil {
			slog.WarnContext(ctx, "couldn't check a tracking domain", "domain", domains[i].ID, "error", err)
		}
	}

	return nil
}

func watch(ctx context.Context, domain *models.TrackingDomain) error {
	driver, target, region, err := reach(ctx, domain)
	if err != nil {
		return err
	}
	answers, err := driver.AnswersTracking(ctx, target, domain.Host)
	if err != nil {
		return err
	}
	if answers {
		return model.Update(ctx, domain, db.Values{"checked_at": date.Now(ctx)})
	}
	if err := use(ctx, driver, target, region, ""); err != nil {
		return err
	}
	if err := model.Update(ctx, domain, db.Values{"status": models.TrackingPointing, "started_at": date.Now(ctx), "checked_at": date.Now(ctx)}); err != nil {
		return err
	}
	workspace, err := model.Find[models.Workspace](ctx, domain.WorkspaceID)
	if err != nil {
		return err
	}
	page, err := urls.Route(ctx, "deliverability.show", "workspace", workspace.Slug, "tab", "monitoring")
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, &workspace, notifications.Notice{
		Subject: domain.Host + " stopped answering",
		Title:   "Your links use Amazon’s domain again",
		Body: []string{
			"New emails no longer send their links through " + domain.Host + ", because it doesn’t answer. Links in emails you already sent don’t work until it does.",
			"Its CNAME record was probably removed. Put it back, then press Check now.",
		},
		Action: "See the record", URL: page,
	})
}
