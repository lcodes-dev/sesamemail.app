package deliverability

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/aws/iam"
	"app/dns"
	"app/models"
)

const (
	// busyDay and busyDays are the steady volume an IP of your own needs to keep its name.
	busyDay  = 3000
	busyDays = 16
	// A dedicated IP costs a fee a month and more per email, on accounts that don't have it in their plan.
	poolCost     = 15.0
	costPerEmail = 0.08 / 1000
)

type regionSettings struct {
	ID     uuid.UUID `json:"id"`
	Region string    `json:"region"`
	// Dedicated says campaigns go out from IPs of the customer's own.
	Dedicated bool     `json:"dedicated"`
	IPs       []string `json:"ips"`
	// Suggested is a region that sends enough, steadily enough, for dedicated IPs to help.
	Suggested bool `json:"suggested"`
	// Emails and Cost are the last 30 days' campaigns and what they would have cost from dedicated IPs.
	Emails            int64             `json:"emails"`
	Cost              float64           `json:"cost"`
	FromDedicated     *int64            `json:"from_dedicated"`
	Listings          []dns.Listing     `json:"listings"`
	ListingsCheckedAt *time.Time        `json:"listings_checked_at"`
	EveryRegion       bool              `json:"every_region"`
	ChecksAddresses   bool              `json:"checks_addresses"`
	Tracking          *trackingSettings `json:"tracking"`
}

func regionsOf(ctx context.Context, workspace *models.Workspace) ([]regionSettings, error) {
	regions, err := workspace.Regions().WhereEq("wiring_status", models.WiringReady).WhereNotNull("mktg_config_set").OrderBy("region").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]regionSettings, len(regions))
	for i, region := range regions {
		row := regionSettings{
			ID: region.ID, Region: region.Region, Dedicated: region.DedicatedPool != nil, IPs: []string{},
			Listings: []dns.Listing{}, ListingsCheckedAt: region.ListingsCheckedAt,
			EveryRegion: region.EveryRegion, ChecksAddresses: region.ChecksAddresses,
		}
		if region.DedicatedIPs != nil {
			row.IPs = region.DedicatedIPs.V
		}
		if region.Listings != nil {
			row.Listings = region.Listings.V
		}
		if row.Tracking, err = trackingOf(ctx, &region); err != nil {
			return nil, err
		}
		if row.Emails, row.Suggested, err = steadyVolume(ctx, &region); err != nil {
			return nil, err
		}
		row.Cost = poolCost + float64(row.Emails)*costPerEmail
		if row.Dedicated {
			share, err := db.Select[int64](ctx, `
				select coalesce(round(100.0 * count(*) filter (where dedicated) / nullif(count(*), 0)), 0)::bigint from email_events
				where workspace_id = ? and region = ? and event_type = ? and dedicated is not null and occurred_at >= ?`,
				region.WorkspaceID, region.Region, models.DeliveryEvent, date.Now(ctx).AddDate(0, 0, -7))
			if err != nil {
				return nil, err
			}
			row.FromDedicated = &share[0]
		}
		rows[i] = row
	}

	return rows, nil
}

// steadyVolume counts the region's campaign email of the last 30 days, and says whether it's enough on most days, clean,
// and not being won back anywhere: IPs of your own don't mend a bad name.
func steadyVolume(ctx context.Context, region *models.ConnectionRegion) (int64, bool, error) {
	since := models.Today(ctx).AddDays(-30)
	rows, err := db.Select[struct {
		Sent int64
		Busy int64
		Held int64
	}](ctx, `
		select coalesce(sum(sent), 0)::bigint as sent, count(*) filter (where sent >= ?) as busy,
		       (select count(*) from sender_providers join identities on identities.id = sender_providers.identity_id
		        where identities.connection_region_id = ? and stage is not null) as held
		from (
			select day, sum(sent) as sent from sender_days join identities on identities.id = sender_days.identity_id
			where identities.connection_region_id = ? and day >= ? group by day
		) daily`, busyDay, region.ID, region.ID, since)
	if err != nil {
		return 0, false, err
	}
	volume := rows[0]
	if volume.Busy < busyDays || volume.Held > 0 || region.DedicatedPool != nil {
		return volume.Sent, false, nil
	}
	now := date.Now(ctx)
	stats, err := models.DeliveryStatsOf(ctx, models.StatsQuery{WorkspaceID: region.WorkspaceID, From: now.AddDate(0, 0, -30), To: now, Stream: models.MarketingStream})
	if err != nil {
		return 0, false, err
	}

	return volume.Sent, len(stats) == 0 || stats[0].ComplaintRate() < someComplaints, nil
}

// DedicatedIPs send a region's campaigns from IPs only the customer uses, which Amazon warms up.
type DedicatedIPs struct{}

func (DedicatedIPs) Store(r *web.Request) *web.Response {
	connection, region, refusal := changeRegion(r)
	if refusal != nil {
		return refusal
	}
	if err := actions.UseDedicatedIPs(r, connection, &region, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Campaigns from "+region.Region+" now move to your own IPs, a little more each day.")

	return web.Back()
}

func (DedicatedIPs) Destroy(r *web.Request) *web.Response {
	connection, region, refusal := changeRegion(r)
	if refusal != nil {
		return refusal
	}
	if err := actions.UseSharedIPs(r, connection, &region, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Campaigns from "+region.Region+" go out from Amazon's shared IPs again.")

	return web.Back()
}

// Switches are the region's settings that are just on or off.
type Switches struct{}

type Switch struct {
	EveryRegion     *bool `json:"every_region"`
	ChecksAddresses *bool `json:"checks_addresses"`
}

func (f *Switch) Rules() validation.Rules { return validation.For(f) }

func (Switches) Update(r *web.Request) *web.Response {
	connection, region, refusal := changeRegion(r)
	if refusal != nil {
		return refusal
	}
	form, err := r.Validate[Switch]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if form.EveryRegion != nil {
		if err := actions.UseEveryRegion(r, connection, &region, user, *form.EveryRegion); err != nil {
			return web.Fail(err)
		}
	}
	if form.ChecksAddresses != nil {
		if err := actions.CheckAddresses(r, connection, &region, user, *form.ChecksAddresses); err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}

// changeRegion loads the region for an owner to change in AWS, or the response that says why it can't be.
func changeRegion(r *web.Request) (*models.AwsConnection, models.ConnectionRegion, *web.Response) {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return nil, models.ConnectionRegion{}, web.Fail(err)
	}
	region, err := model.Related[models.ConnectionRegion](&workspace, "connection_regions").WhereNotNull("mktg_config_set").FromRoute(r, "region")
	if err != nil {
		return nil, region, web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return nil, region, web.Fail(err)
	}
	if connection.Lacks(iam.DedicatedIPsSince) {
		return nil, region, web.Invalid("region", "Update Sesame's permissions in AWS first.")
	}

	return connection, region, nil
}
