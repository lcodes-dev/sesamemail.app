package workflows

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/models"
	"app/services"
)

const events = "sesame-events"

var eventPipeline = pipeline{topic: events, route: "webhooks.ses.events"}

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

// WireRegion builds a region's event pipeline (SNS topic subscribed to Sesame's HTTPS webhook), turns on the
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
	wired, err := eventPipeline.wire(run, w.loadTarget, w.saveTopic)
	if err != nil {
		return err
	}
	if err := run.Do("save subscription", func(ctx context.Context) error { return w.saveSubscription(ctx, wired.SubscriptionARN) }); err != nil {
		return err
	}
	throttled := workflow.Tries(aws.ThrottledStepTries)
	if err := run.Do("enable account suppression", w.enableSuppression, throttled); err != nil {
		return err
	}
	// The two configuration sets don't depend on each other, so each is set up in its own goroutine.
	setUp := make([]*workflow.Task[struct{}], len(streams))
	for i, stream := range streams {
		setUp[i] = run.Go("create "+stream.label+" configuration set", func(ctx context.Context) (struct{}, error) {
			return withoutResult(w.createConfigurationSet(db.Concurrent(ctx), stream))
		}, throttled)
	}
	if err := waitAll(setUp); err != nil {
		return err
	}
	for i, stream := range streams {
		setUp[i] = run.Go("put "+stream.label+" event destination", func(ctx context.Context) (struct{}, error) {
			return withoutResult(w.putEventDestination(db.Concurrent(ctx), stream, wired.TopicARN))
		}, throttled)
	}
	if err := waitAll(setUp); err != nil {
		return err
	}

	return run.Do("mark wired", w.markWired)
}

func (w WireRegion) Failed(ctx context.Context, err error) error {
	region, connection, findErr := findRegion(ctx, w.ConnectionRegionID)
	if findErr != nil || connection.CredentialVersion != w.CredentialVersion {
		return ignoreNotFound(findErr)
	}

	return model.Update(ctx, &region, db.Values{"wiring_status": models.WiringFailed, "wiring_error": failureMessage(err)})
}

func (w WireRegion) loadTarget(ctx context.Context) (regionTarget, error) {
	region, connection, driver, err := w.load(ctx)

	return regionTarget{connection: connection, regionID: region.ID, region: region.Region, driver: driver}, err
}

func (w WireRegion) saveTopic(ctx context.Context, topicARN string) error {
	region, _, _, err := w.load(ctx)
	if err != nil {
		return err
	}

	return model.Update(ctx, &region, db.Values{"topic_arn": topicARN})
}

func (w WireRegion) saveSubscription(ctx context.Context, subscriptionARN string) error {
	region, _, _, err := w.load(ctx)
	if err != nil {
		return err
	}

	return model.Update(ctx, &region, db.Values{"subscription_arn": subscriptionARN})
}

func (w WireRegion) enableSuppression(ctx context.Context) error {
	region, connection, driver, err := w.load(ctx)
	if err != nil {
		return err
	}

	_, err = RecordAWSCall(ctx, connection.Subject(), "ses:PutAccountSuppressionAttributes · "+region.Region,
		func() (struct{}, error) {
			return withoutResult(driver.EnableAccountSuppression(ctx, connection.Target(region.Region)))
		},
		func(struct{}) *string { return new("bounces and complaints") },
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

func (w WireRegion) createConfigurationSet(ctx context.Context, stream stream) error {
	region, connection, driver, name, err := w.loadStream(ctx, stream)
	if err != nil {
		return err
	}

	_, err = RecordAWSCall(ctx, connection.Subject(), fmt.Sprintf("ses:CreateConfigurationSet %s · %s", name, region.Region),
		func() (struct{}, error) {
			return withoutResult(driver.CreateConfigurationSet(ctx, connection.Target(region.Region), name))
		},
		NoCallDetail,
	)
	if err != nil {
		return err
	}

	return model.Update(ctx, &region, db.Values{stream.column: name})
}

func (w WireRegion) putEventDestination(ctx context.Context, stream stream, topicARN string) error {
	region, connection, driver, name, err := w.loadStream(ctx, stream)
	if err != nil {
		return err
	}
	destination := aws.EventDestination{Name: events, TopicARN: topicARN, EventTypes: stream.events}

	_, err = RecordAWSCall(ctx, connection.Subject(), fmt.Sprintf("ses:CreateConfigurationSetEventDestination %s · %s", name, region.Region),
		func() (struct{}, error) {
			return withoutResult(driver.PutEventDestination(ctx, connection.Target(region.Region), name, destination))
		},
		func(struct{}) *string { return new("→ " + events) },
	)

	return err
}

func (w WireRegion) loadStream(ctx context.Context, stream stream) (models.ConnectionRegion, models.AwsConnection, aws.Driver, string, error) {
	region, connection, driver, err := w.load(ctx)
	if err != nil {
		return region, connection, nil, "", err
	}
	workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
	if err != nil {
		return region, connection, nil, "", err
	}

	return region, connection, driver, stream.configurationSet(&workspace), nil
}

func findRegion(ctx context.Context, id uuid.UUID) (models.ConnectionRegion, models.AwsConnection, error) {
	region, err := model.Find[models.ConnectionRegion](ctx, id)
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
	connection, err := CurrentConnection(ctx, region.AwsConnectionID, credentialVersion)
	if err != nil {
		return region, connection, nil, err
	}
	driver, err := services.From(ctx).AWS()

	return region, connection, driver, err
}
