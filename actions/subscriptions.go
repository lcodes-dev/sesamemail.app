package actions

import (
	"context"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/aws"
	"app/models"
	"app/services"
)

// Subscribed is where a region's topic reports to.
type Subscribed struct {
	Topic    string
	Endpoint string
}

// SubscribeRegion points the topics of a wired region at this server. SNS keeps a subscription that is already there.
func SubscribeRegion(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion) ([]Subscribed, error) {
	var done []Subscribed
	if region.WiringStatus == models.WiringReady && region.TopicARN != nil {
		endpoint, err := urls.Route(ctx, "webhooks.ses.events", "connection_region", region.ID)
		if err != nil {
			return done, err
		}
		arn, err := driver.SubscribeHTTPS(ctx, region.Target(), *region.TopicARN, endpoint)
		if err != nil {
			return done, err
		}
		if region.SubscriptionARN == nil || *region.SubscriptionARN != arn {
			if err := model.Update(ctx, region, db.Values{"subscription_arn": arn}); err != nil {
				return done, err
			}
		}
		done = append(done, Subscribed{Topic: "Events", Endpoint: endpoint})
	}
	if region.ReceivingStatus != nil && *region.ReceivingStatus == models.WiringReady && region.InboundTopicARN != nil {
		endpoint, err := urls.Route(ctx, "webhooks.ses.inbound", "connection_region", region.ID)
		if err != nil {
			return done, err
		}
		if _, err := driver.SubscribeHTTPS(ctx, region.Target(), *region.InboundTopicARN, endpoint); err != nil {
			return done, err
		}
		done = append(done, Subscribed{Topic: "Inbound", Endpoint: endpoint})
	}

	return done, nil
}

// KeepSubscriptions brings back subscriptions that disappeared. Without one, bounces and complaints stop arriving and
// nothing else would show it.
func KeepSubscriptions(ctx context.Context) error {
	regions, err := model.Query[models.ConnectionRegion]().Scope(models.ActiveRegions).Get(ctx)
	if err != nil || len(regions) == 0 {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	for i := range regions {
		region := &regions[i]
		before := region.SubscriptionARN
		if _, err := SubscribeRegion(ctx, driver, region); err != nil {
			slog.WarnContext(ctx, "couldn't check the SNS subscriptions", "region", region.ID, "error", err)
			continue
		}
		if before != nil && *before != *region.SubscriptionARN {
			slog.WarnContext(ctx, "the SNS subscription for delivery events was gone, subscribed again", "region", region.ID)
		}
	}

	return nil
}
