// Package ses shares helpers across the SES ingest, inbound, and sending sub-packages.
package ses

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/task"

	"app/actions"
	"app/aws"
	"app/models"
	"app/services"
)

// regionsAtOnce is high because each region's poll is one idle long-poll request.
const regionsAtOnce = 256

// RegionPoller configures PollRegions for one kind of per-region SQS queue.
type RegionPoller struct {
	LockPrefix string
	Operation  string
	QueueURL   func(*models.ConnectionRegion) string
	Problem    func(region string) string
	Handle     func(context.Context, *models.ConnectionRegion, aws.QueueMessage) error
}

// PollRegions drains each region's SQS queue concurrently under a per-region lock, degrading or restoring its AWS
// connection on access errors and reporting other failures without blocking sibling regions.
func PollRegions(ctx context.Context, regions []models.ConnectionRegion, poller RegionPoller) error {
	return task.Each(ctx, regions, regionsAtOnce, func(ctx context.Context, region models.ConnectionRegion) error {
		_, err := cache.Lock(poller.LockPrefix+":"+region.ID.String(), time.Minute).Run(ctx, func(ctx context.Context) error {
			return pollRegion(ctx, &region, poller)
		})
		if err != nil {
			laravel.Report(ctx, fmt.Errorf("%s in %s for connection %s: %w", poller.Operation, region.Region, region.AwsConnectionID, err))
		}

		return nil
	})
}

func pollRegion(ctx context.Context, region *models.ConnectionRegion, poller RegionPoller) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	err = aws.Drain(ctx, driver, region.Target(), poller.QueueURL(region), func(ctx context.Context, message aws.QueueMessage) error {
		return poller.Handle(ctx, region, message)
	})
	if denied, ok := errors.AsType[*aws.AccessDenied](err); ok {
		return actions.DegradeConnection(ctx, region.AwsConnectionID, poller.Problem(region.Region), denied.Error())
	} else if err != nil {
		return err
	}

	return models.RestoreConnection(ctx, region.AwsConnectionID, poller.Problem(region.Region))
}
