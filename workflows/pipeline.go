package workflows

import (
	"context"
	"fmt"

	"go.laravel.com/urls"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/models"
)

// pipeline is how something SES reports reaches Sesame: an SNS topic pushing to an HTTPS webhook endpoint.
// Delivery events and received email each have one per region.
type pipeline struct {
	topic string
	route string
}

// wiredPipeline is what a wired pipeline's consumer needs to know.
type wiredPipeline struct {
	TopicARN        string `json:"topic_arn"`
	SubscriptionARN string `json:"subscription_arn"`
}

// regionTarget is the connection a run wires a region of, loaded again by each step.
type regionTarget struct {
	connection models.AwsConnection
	regionID   uuid.UUID
	region     string
	driver     aws.Driver
}

func (t regionTarget) target() aws.Target { return t.connection.Target(t.region) }

// wire creates the SNS topic, persists its ARN via saveTopic so the webhook handler recognizes it immediately,
// then subscribes the HTTPS webhook endpoint.
func (p pipeline) wire(
	run *workflow.Run,
	load func(context.Context) (regionTarget, error),
	saveTopic func(context.Context, string) error,
) (wiredPipeline, error) {
	topicARN, err := run.Step("create topic", func(ctx context.Context) (string, error) {
		return recordRegionCall(ctx, load, "sns:CreateTopic "+p.topic, func(at regionTarget) (string, error) {
			return at.driver.CreateTopic(ctx, at.target(), p.topic)
		})
	})
	if err != nil {
		return wiredPipeline{}, err
	}
	if err := run.Do("save topic", func(ctx context.Context) error { return saveTopic(ctx, topicARN) }); err != nil {
		return wiredPipeline{}, err
	}
	subscriptionARN, err := run.Step("subscribe", func(ctx context.Context) (string, error) {
		return recordRegionCall(ctx, load, fmt.Sprintf("sns:Subscribe %s → webhook", p.topic), func(at regionTarget) (string, error) {
			endpoint, err := urls.Route(ctx, p.route, "connection_region", at.regionID)
			if err != nil {
				return "", err
			}
			return at.driver.SubscribeHTTPS(ctx, at.target(), topicARN, endpoint)
		})
	})

	return wiredPipeline{TopicARN: topicARN, SubscriptionARN: subscriptionARN}, err
}

// recordRegionCall makes one AWS call in a region and records it in the connection's setup log.
func recordRegionCall[T any](ctx context.Context, load func(context.Context) (regionTarget, error), label string, call func(regionTarget) (T, error)) (T, error) {
	at, err := load(ctx)
	if err != nil {
		return *new(T), err
	}

	return RecordAWSCall(ctx, at.connection.Subject(), label+" · "+at.region, func() (T, error) { return call(at) }, NoCallDetail)
}
