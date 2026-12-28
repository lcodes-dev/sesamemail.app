package commands

import (
	"context"
	"flag"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/actions"
	"app/aws"
	"app/models"
	"app/onboarding"
	"app/services"
)

// AwsSyncWebhooks subscribes every active region's SNS topics (events and inbound) plus the single onboarding
// topic to the application's current APP_URL webhook endpoints.
type AwsSyncWebhooks struct {
	ifChanged bool
}

// syncedURLKey holds the APP_URL the webhooks last pointed at, so `start` re-points them only after it changes.
const syncedURLKey = "aws.webhooks_synced_url"

func (s *AwsSyncWebhooks) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&s.ifChanged, "if-changed", false, "Do nothing when APP_URL hasn't changed since the last sync")
}

func (*AwsSyncWebhooks) Name() string { return "aws:sync-webhooks" }
func (*AwsSyncWebhooks) Description() string {
	return "Subscribe all wired AWS SNS topics (events, inbound, onboarding) to this server's current APP_URL webhooks"
}

func (s *AwsSyncWebhooks) Run(ctx context.Context, c *console.Console) error {
	appURL := config.From(ctx).App.URL
	if s.ifChanged {
		synced, _, err := cache.Get[string](ctx, syncedURLKey)
		if err != nil || synced == appURL {
			return err
		}
	}

	if err := s.sync(ctx, c); err != nil {
		return err
	}

	return cache.Put(ctx, syncedURLKey, appURL, 10*365*24*time.Hour)
}

func (*AwsSyncWebhooks) sync(ctx context.Context, c *console.Console) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	regions, err := model.Query[models.ConnectionRegion]().Scope(models.ActiveRegions).Get(ctx)
	if err != nil {
		return err
	}
	for i := range regions {
		region := &regions[i]
		subscribed, err := actions.SubscribeRegion(ctx, driver, region)
		for _, topic := range subscribed {
			c.Line(fmt.Sprintf("%-7s %s → %s", topic.Topic, region.Region, topic.Endpoint))
		}
		if err != nil {
			return err
		}
	}

	setup, err := onboarding.OfServer(ctx)
	if err != nil {
		return err
	}
	if setup != nil {
		endpoint, err := urls.Route(ctx, "webhooks.aws.onboarding")
		if err != nil {
			return err
		}
		topicARN, err := openCallbacks(ctx, driver, aws.Workload(setup.Region), setup.Topic, endpoint)
		if err != nil {
			return err
		}
		c.Line("Onboard " + setup.Region + " (" + topicARN + ") → " + endpoint)
	}

	return nil
}
