package workflows

import (
	"context"
	"fmt"

	"go.laravel.com/workflow"

	"app/aws"
	"app/models"
)

// pipeline is how something SES reports reaches Sesame: an SNS topic feeding an SQS queue, which moves what it
// can't deliver to a dead-letter queue. Delivery events and received email each have one per region.
type pipeline struct {
	topic       string
	queue       string
	deadLetters string
}

// wiredPipeline is what a wired pipeline's consumer needs to know.
type wiredPipeline struct {
	TopicARN        string       `json:"topic_arn"`
	Queue           aws.QueueRef `json:"queue"`
	SubscriptionARN string       `json:"subscription_arn"`
}

// regionTarget is the connection a run wires a region of, loaded again by each step.
type regionTarget struct {
	connection models.AwsConnection
	region     string
	driver     aws.Driver
}

func (t regionTarget) target() aws.Target { return t.connection.Target(t.region) }

// wire creates the pipeline in one region, one tracked step per call, so the setup log shows each and a failed run
// resumes at the call that failed.
func (p pipeline) wire(run *workflow.Run, load func(context.Context) (regionTarget, error)) (wiredPipeline, error) {
	topicARN, err := run.Step("create topic", func(ctx context.Context) (string, error) {
		return recordRegionCall(ctx, load, "sns:CreateTopic "+p.topic, func(at regionTarget) (string, error) {
			return at.driver.CreateTopic(ctx, at.target(), p.topic)
		})
	})
	if err != nil {
		return wiredPipeline{}, err
	}
	deadLetters, err := run.Step("create dead-letter queue", func(ctx context.Context) (aws.QueueRef, error) {
		return recordRegionCall(ctx, load, "sqs:CreateQueue "+p.deadLetters, func(at regionTarget) (aws.QueueRef, error) {
			return at.driver.CreateQueue(ctx, at.target(), aws.QueueSpec{Name: p.deadLetters})
		})
	})
	if err != nil {
		return wiredPipeline{}, err
	}
	queue, err := run.Step("create queue", func(ctx context.Context) (aws.QueueRef, error) {
		return recordRegionCall(ctx, load, "sqs:CreateQueue "+p.queue, func(at regionTarget) (aws.QueueRef, error) {
			return at.driver.CreateQueue(ctx, at.target(), aws.QueueSpec{Name: p.queue, DeadLetterARN: deadLetters.ARN, PublisherTopicARN: topicARN})
		})
	})
	if err != nil {
		return wiredPipeline{}, err
	}
	subscriptionARN, err := run.Step("subscribe", func(ctx context.Context) (string, error) {
		return recordRegionCall(ctx, load, fmt.Sprintf("sns:Subscribe %s → %s", p.topic, p.queue), func(at regionTarget) (string, error) {
			return at.driver.Subscribe(ctx, at.target(), topicARN, queue.ARN)
		})
	})

	return wiredPipeline{TopicARN: topicARN, Queue: queue, SubscriptionARN: subscriptionARN}, err
}

// recordRegionCall makes one AWS call in a region and records it in the connection's setup log.
func recordRegionCall[T any](ctx context.Context, load func(context.Context) (regionTarget, error), label string, call func(regionTarget) (T, error)) (T, error) {
	at, err := load(ctx)
	if err != nil {
		return *new(T), err
	}

	return models.RecordAWSCall(ctx, at.connection.Subject(), label+" · "+at.region, func() (T, error) { return call(at) }, models.NoCallDetail)
}
