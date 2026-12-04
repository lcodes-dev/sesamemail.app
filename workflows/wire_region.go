package workflows

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/models"
	"app/services"
	"app/services/aws"
)

const (
	events      = "sesame-events"
	deadLetters = "sesame-events-dlq"
)

// WireRegion builds a region's event pipeline (SNS topic, SQS queue and its dead-letter queue), turns on the
// account suppression list, then provisions the connection's workspace there.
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
	if err := run.Do("enable account suppression", w.enableSuppression, workflow.Tries(aws.ThrottledStepTries)); err != nil {
		return err
	}
	if err := run.Do("mark wired", w.markWired); err != nil {
		return err
	}

	return run.Do("provision workspace", w.provisionWorkspace)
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

func (w WireRegion) provisionWorkspace(ctx context.Context) error {
	region, connection, _, err := w.load(ctx)
	if err != nil || connection.WorkspaceID == nil {
		return err
	}

	workspaceRegion, _, err := model.UpdateOrCreate[models.WorkspaceRegion](ctx,
		db.Values{"workspace_id": *connection.WorkspaceID, "region": region.Region},
		db.Values{
			"connection_region_id": region.ID,
			"status":               models.WorkspaceRegionProvisioning,
			"provision_error":      nil,
		})
	if err != nil {
		return err
	}

	return startOnce(ctx, ProvisionWorkspaceRegion{WorkspaceRegionID: workspaceRegion.ID, CredentialVersion: w.CredentialVersion})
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
