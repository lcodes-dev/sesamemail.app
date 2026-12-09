package workflows

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/internal/aws"
	"app/models"
	"app/services"
)

const (
	events      = "sesame-events"
	deadLetters = "sesame-events-dlq"
)

var transactionalEvents = []string{"SEND", "REJECT", "BOUNCE", "COMPLAINT", "DELIVERY", "DELIVERY_DELAY", "RENDERING_FAILURE"}

// stream is one of a workspace's two configuration sets: marketing mail also tracks opens and clicks.
type stream struct {
	label  string
	suffix string
	column string
	events []string
}

var streams = []stream{
	{label: "transactional", column: "config_set", events: transactionalEvents},
	{label: "marketing", suffix: "-mktg", column: "mktg_config_set", events: slices.Concat(transactionalEvents, []string{"OPEN", "CLICK"})},
}

func (s stream) configurationSet(workspace *models.Workspace) string {
	return "sesame-" + workspace.Slug + s.suffix
}

// WireRegion builds a region's event pipeline (SNS topic, SQS queue and its dead-letter queue), turns on the
// account suppression list, then creates the workspace's two configuration sets there.
type WireRegion struct {
	ConnectionRegionID uuid.UUID `json:"connection_region_id"`
	CredentialVersion  int32     `json:"credential_version"`
}

func (WireRegion) WorkflowName() string { return "aws.wire_region" }

func (w WireRegion) Key() string {
	return fmt.Sprintf("aws.wire_region.%s.v%d", w.ConnectionRegionID, w.CredentialVersion)
}

func (w WireRegion) Handle(run *workflow.Run) error {
	topicARN, err := run.Step("create topic", w.createTopic)
	if err != nil {
		return err
	}
	deadLetterQueue, err := run.Step("create dead-letter queue", w.createQueue(aws.QueueSpec{Name: deadLetters}))
	if err != nil {
		return err
	}
	queue, err := run.Step("create queue", w.createQueue(aws.QueueSpec{
		Name:              events,
		DeadLetterARN:     deadLetterQueue.ARN,
		PublisherTopicARN: topicARN,
	}))
	if err != nil {
		return err
	}

	if err := run.Do("subscribe", w.subscribe(topicARN, queue.ARN)); err != nil {
		return err
	}
	throttled := workflow.Tries(aws.ThrottledStepTries)
	if err := run.Do("enable account suppression", w.enableSuppression, throttled); err != nil {
		return err
	}
	for _, stream := range streams {
		if err := run.Do("create "+stream.label+" configuration set", w.createConfigurationSet(stream), throttled); err != nil {
			return err
		}
		if err := run.Do("put "+stream.label+" event destination", w.putEventDestination(stream, topicARN), throttled); err != nil {
			return err
		}
	}

	return run.Do("mark wired", w.markWired)
}

func (w WireRegion) Failed(ctx context.Context, err error) error {
	region, connection, findErr := w.find(ctx)
	if findErr != nil || connection.CredentialVersion != w.CredentialVersion {
		return ignoreNotFound(findErr)
	}

	return model.Update(ctx, &region, db.Values{"wiring_status": models.WiringFailed, "wiring_error": failureMessage(err)})
}

func (w WireRegion) createTopic(ctx context.Context) (string, error) {
	region, connection, driver, err := w.load(ctx)
	if err != nil {
		return "", err
	}

	topicARN, err := models.Track(ctx, connection.Subject(), fmt.Sprintf("sns:CreateTopic %s · %s", events, region.Region),
		func() (string, error) { return driver.CreateTopic(ctx, connection.Target(region.Region), events) },
		models.NoDetail,
	)
	if err != nil {
		return "", err
	}

	return topicARN, model.Update(ctx, &region, db.Values{"topic_arn": topicARN})
}

func (w WireRegion) createQueue(spec aws.QueueSpec) func(context.Context) (aws.QueueRef, error) {
	return func(ctx context.Context) (aws.QueueRef, error) {
		region, connection, driver, err := w.load(ctx)
		if err != nil {
			return aws.QueueRef{}, err
		}

		queue, err := models.Track(ctx, connection.Subject(), fmt.Sprintf("sqs:CreateQueue %s · %s", spec.Name, region.Region),
			func() (aws.QueueRef, error) { return driver.CreateQueue(ctx, connection.Target(region.Region), spec) },
			models.NoDetail,
		)
		if err != nil || spec.Name != events {
			return queue, err
		}

		return queue, model.Update(ctx, &region, db.Values{"queue_url": queue.URL, "queue_arn": queue.ARN})
	}
}

func (w WireRegion) subscribe(topicARN, queueARN string) func(context.Context) error {
	return func(ctx context.Context) error {
		region, connection, driver, err := w.load(ctx)
		if err != nil {
			return err
		}

		subscriptionARN, err := models.Track(ctx, connection.Subject(), fmt.Sprintf("sns:Subscribe %s → %s · %s", events, events, region.Region),
			func() (string, error) {
				return driver.Subscribe(ctx, connection.Target(region.Region), topicARN, queueARN)
			},
			models.NoDetail,
		)
		if err != nil {
			return err
		}

		return model.Update(ctx, &region, db.Values{"subscription_arn": subscriptionARN})
	}
}

func (w WireRegion) enableSuppression(ctx context.Context) error {
	region, connection, driver, err := w.load(ctx)
	if err != nil {
		return err
	}

	_, err = models.Track(ctx, connection.Subject(), "ses:PutAccountSuppressionAttributes · "+region.Region,
		func() (struct{}, error) {
			return done(driver.EnableAccountSuppression(ctx, connection.Target(region.Region)))
		},
		func(struct{}) *string { return detail("bounces and complaints") },
	)

	return err
}

func (w WireRegion) markWired(ctx context.Context) error {
	region, _, _, err := w.load(ctx)
	if err != nil {
		return err
	}

	return model.Update(ctx, &region, db.Values{"wiring_status": models.WiringReady, "wiring_error": nil})
}

func (w WireRegion) createConfigurationSet(stream stream) func(context.Context) error {
	return func(ctx context.Context) error {
		region, connection, driver, err := w.load(ctx)
		if err != nil {
			return err
		}
		workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
		if err != nil {
			return err
		}
		name := stream.configurationSet(&workspace)

		_, err = models.Track(ctx, connection.Subject(), fmt.Sprintf("ses:CreateConfigurationSet %s · %s", name, region.Region),
			func() (struct{}, error) {
				return done(driver.CreateConfigurationSet(ctx, connection.Target(region.Region), name))
			},
			models.NoDetail,
		)
		if err != nil {
			return err
		}

		return model.Update(ctx, &region, db.Values{stream.column: name})
	}
}

func (w WireRegion) putEventDestination(stream stream, topicARN string) func(context.Context) error {
	return func(ctx context.Context) error {
		region, connection, driver, err := w.load(ctx)
		if err != nil {
			return err
		}
		workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
		if err != nil {
			return err
		}
		name := stream.configurationSet(&workspace)
		destination := aws.EventDestination{Name: events, TopicARN: topicARN, EventTypes: stream.events}

		_, err = models.Track(ctx, connection.Subject(), fmt.Sprintf("ses:CreateConfigurationSetEventDestination %s · %s", name, region.Region),
			func() (struct{}, error) {
				return done(driver.PutEventDestination(ctx, connection.Target(region.Region), name, destination))
			},
			func(struct{}) *string { return detail("→ " + events) },
		)

		return err
	}
}

func (w WireRegion) find(ctx context.Context) (models.ConnectionRegion, models.AwsConnection, error) {
	region, err := model.Find[models.ConnectionRegion](ctx, w.ConnectionRegionID)
	if err != nil {
		return region, models.AwsConnection{}, err
	}
	connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)

	return region, connection, err
}

func (w WireRegion) load(ctx context.Context) (models.ConnectionRegion, models.AwsConnection, aws.Driver, error) {
	return loadRegion(ctx, w.ConnectionRegionID, w.CredentialVersion)
}

// loadRegion is a connection region with its connection, as long as the connection's credentials are still the
// version the run started with.
func loadRegion(ctx context.Context, id uuid.UUID, credentialVersion int32) (models.ConnectionRegion, models.AwsConnection, aws.Driver, error) {
	region, err := model.Find[models.ConnectionRegion](ctx, id)
	if err != nil {
		return region, models.AwsConnection{}, nil, err
	}
	connection, err := models.CurrentConnection(ctx, region.AwsConnectionID, credentialVersion)
	if err != nil {
		return region, connection, nil, err
	}
	driver, err := services.From(ctx).AWS()

	return region, connection, driver, err
}
