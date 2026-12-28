package actions

import (
	"context"
	"log/slog"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/aws"
	"app/dns"
	"app/models"
	"app/notifications"
	"app/services"
)

// UseDedicatedIPs moves the region's campaigns to IPs of the customer's own, which AWS warms and scales. Account email
// stays on the shared ones, where a few emails a day do better.
func UseDedicatedIPs(ctx context.Context, connection *models.AwsConnection, region *models.ConnectionRegion, user *models.User) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	pool := *region.MktgConfigSet
	target := connection.Target(region.Region)
	if err := driver.CreateDedicatedPool(ctx, target, pool); err != nil {
		return err
	}
	if err := driver.PutDelivery(ctx, target, *region.MktgConfigSet, aws.Delivery{Pool: pool, EveryRegion: region.EveryRegion}); err != nil {
		return err
	}
	ips, err := driver.DedicatedIPs(ctx, target, pool)
	if err != nil {
		return err
	}

	return changeRegion(ctx, region, user, "region.dedicated_ips_on", db.Values{
		"dedicated_pool": pool, "dedicated_since": date.Now(ctx), "dedicated_ips": db.NewJSON(ips),
	})
}

// UseSharedIPs moves campaigns back before deleting the pool, which ends its charges.
func UseSharedIPs(ctx context.Context, connection *models.AwsConnection, region *models.ConnectionRegion, user *models.User) error {
	if region.DedicatedPool == nil {
		return nil
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	target := connection.Target(region.Region)
	if err := driver.PutDelivery(ctx, target, *region.MktgConfigSet, aws.Delivery{EveryRegion: region.EveryRegion}); err != nil {
		return err
	}
	if err := driver.DeleteDedicatedPool(ctx, target, *region.DedicatedPool); err != nil {
		return err
	}

	return changeRegion(ctx, region, user, "region.dedicated_ips_off", db.Values{"dedicated_pool": nil, "dedicated_since": nil, "dedicated_ips": nil})
}

// UseEveryRegion lets SES deliver campaigns from shared IPs of other regions too, or only from this one's.
func UseEveryRegion(ctx context.Context, connection *models.AwsConnection, region *models.ConnectionRegion, user *models.User, on bool) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	delivery := aws.Delivery{EveryRegion: on}
	if region.DedicatedPool != nil {
		delivery.Pool = *region.DedicatedPool
	}
	if err := driver.PutDelivery(ctx, connection.Target(region.Region), *region.MktgConfigSet, delivery); err != nil {
		return err
	}

	return changeRegion(ctx, region, user, "region.shared_ips_changed", db.Values{"every_region": on})
}

// CheckAddresses turns on SES's own address check for campaigns, which AWS charges for, or turns it off.
func CheckAddresses(ctx context.Context, connection *models.AwsConnection, region *models.ConnectionRegion, user *models.User, on bool) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	if err := driver.PutValidation(ctx, connection.Target(region.Region), *region.MktgConfigSet, on); err != nil {
		return err
	}

	return changeRegion(ctx, region, user, "region.address_checks_changed", db.Values{"checks_addresses": on})
}

func changeRegion(ctx context.Context, region *models.ConnectionRegion, user *models.User, action string, values db.Values) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, region, values); err != nil {
			return err
		}
		_, err := models.Audit{
			ActorType: models.ActorUser, ActorID: &user.ID, Action: action, WorkspaceID: &region.WorkspaceID,
			TargetType: "connection_region", TargetID: region.ID.String(), Summary: map[string]any{"region": region.Region},
		}.Record(ctx)

		return err
	})
}

// RefreshDedicatedIPs reads which IPs each pool has now, since AWS adds and removes them with volume, and whether a
// block list has them.
func RefreshDedicatedIPs(ctx context.Context) error {
	regions, err := model.Query[models.ConnectionRegion]().WhereNotNull("dedicated_pool").WhereNull("archived_at").Get(ctx)
	if err != nil || len(regions) == 0 {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	for i := range regions {
		connection, err := model.Find[models.AwsConnection](ctx, regions[i].AwsConnectionID)
		if err != nil {
			return err
		}
		ips, err := driver.DedicatedIPs(ctx, connection.Target(regions[i].Region), *regions[i].DedicatedPool)
		if err != nil {
			slog.WarnContext(ctx, "couldn't read the dedicated IPs", "region", regions[i].ID, "error", err)
			continue
		}
		if err := model.Update(ctx, &regions[i], db.Values{"dedicated_ips": db.NewJSON(ips)}); err != nil {
			return err
		}
		if err := checkBlockLists(ctx, &regions[i], ips); err != nil {
			slog.WarnContext(ctx, "couldn't check the block lists", "region", regions[i].ID, "error", err)
		}
	}

	return nil
}

// checkBlockLists tells the owners about a listing once, when it's new: getting off the list is theirs to ask for.
func checkBlockLists(ctx context.Context, region *models.ConnectionRegion, ips []string) error {
	domains, err := model.Query[models.Identity]().WhereEq("connection_region_id", region.ID).WhereEq("kind", models.DomainIdentity).
		WhereEq("receiving", false).WhereEq("status", models.IdentityVerified).Pluck[string](ctx, "name")
	if err != nil {
		return err
	}
	services := services.From(ctx)
	listings, err := dns.Listings(ctx, services.DNS, services.Sesame.SpamhausKey, ips, domains)
	if err != nil {
		return err
	}
	var known []dns.Listing
	if region.Listings != nil {
		known = region.Listings.V
	}
	if err := model.Update(ctx, region, db.Values{"listings": db.NewJSON(listings), "listings_checked_at": date.Now(ctx)}); err != nil {
		return err
	}
	for _, listing := range listings {
		if slices.Contains(known, listing) {
			continue
		}
		workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
		if err != nil {
			return err
		}

		return notifications.TellOwners(ctx, &workspace, notifications.Notice{
			Subject: listing.Name + " is on a block list",
			Title:   "On " + listing.List + "’s block list",
			Body: []string{
				listing.List + " says " + listing.Name + " sent spam, so some providers may refuse your campaigns.",
				"Look for what caused it first, such as an old list or a jump in volume. Then ask " + listing.List + " to remove it: only you can.",
			},
			Action: "Open " + listing.List, URL: listing.URL,
		})
	}

	return nil
}
