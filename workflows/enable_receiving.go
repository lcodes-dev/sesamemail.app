package workflows

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/internal/aws"
	"app/models"
	"app/services"
)

const (
	Inbound            = "sesame-inbound"
	inboundDeadLetters = "sesame-inbound-dlq"
	ruleSet            = "sesame"
)

// EnableReceiving receives email for a receiving sub-domain: it wires the region for receiving once (bucket,
// topic, queue and an active rule set), then adds the sub-domain's receipt rule.
type EnableReceiving struct {
	IdentityID uuid.UUID `json:"identity_id"`
}

func (EnableReceiving) WorkflowName() string { return "aws.enable_receiving" }

func (e EnableReceiving) Key() string { return "aws.enable_receiving." + e.IdentityID.String() }

func (e EnableReceiving) Handle(run *workflow.Run) error {
	throttled := workflow.Tries(aws.ThrottledStepTries)
	if err := run.Do("wire region", e.wireRegion, throttled); err != nil {
		return err
	}

	return run.Do("add receipt rule", e.addRule, throttled)
}

func (e EnableReceiving) Failed(ctx context.Context, err error) error {
	_, region, _, findErr := e.load(ctx)
	if findErr != nil {
		return ignoreNotFound(findErr)
	}

	return model.Update(ctx, &region, db.Values{"receiving_status": models.WiringFailed, "receiving_error": failureMessage(err)})
}

func (e EnableReceiving) wireRegion(ctx context.Context) error {
	_, region, connection, err := e.load(ctx)
	if err != nil {
		return err
	}
	if region.ReceivingStatus != nil && *region.ReceivingStatus == models.WiringReady {
		return nil
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	target := connection.Target(region.Region)
	accountID := ""
	if connection.AccountID != nil {
		accountID = *connection.AccountID
	}
	bucket := fmt.Sprintf("sesame-inbound-%s-%s", accountID, region.Region)

	err = model.Update(ctx, &region, db.Values{"receiving_status": models.WiringPending, "receiving_error": nil})
	if err != nil {
		return err
	}

	if err := driver.CreateInboundBucket(ctx, target, bucket, accountID); err != nil {
		return aws.StepError(err)
	}
	topicARN, err := driver.CreateTopic(ctx, target, Inbound)
	if err != nil {
		return aws.StepError(err)
	}
	if err := driver.AllowSesPublish(ctx, target, topicARN, accountID); err != nil {
		return aws.StepError(err)
	}
	deadLetters, err := driver.CreateQueue(ctx, target, aws.QueueSpec{Name: inboundDeadLetters})
	if err != nil {
		return aws.StepError(err)
	}
	queue, err := driver.CreateQueue(ctx, target, aws.QueueSpec{
		Name:              Inbound,
		DeadLetterARN:     deadLetters.ARN,
		PublisherTopicARN: topicARN,
	})
	if err != nil {
		return aws.StepError(err)
	}
	if _, err := driver.Subscribe(ctx, target, topicARN, queue.ARN); err != nil {
		return aws.StepError(err)
	}

	active, err := driver.ActiveRuleSet(ctx, target)
	if err != nil {
		return aws.StepError(err)
	}
	if active == "" {
		if err := driver.ActivateRuleSet(ctx, target, ruleSet); err != nil {
			return aws.StepError(err)
		}
		active = ruleSet
	}

	return model.Update(ctx, &region, db.Values{
		"receiving_status":  models.WiringReady,
		"inbound_bucket":    bucket,
		"inbound_queue_url": queue.URL,
		"inbound_rule_set":  active,
		"inbound_topic_arn": topicARN,
	})
}

func (e EnableReceiving) addRule(ctx context.Context) error {
	identity, region, _, err := e.load(ctx)
	if err != nil {
		return err
	}
	if region.InboundRuleSet == nil || region.InboundBucket == nil || region.InboundTopicARN == nil {
		return errors.New("the region isn't wired for receiving yet")
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	return aws.StepError(driver.PutReceiptRule(ctx, identity.Target(), *region.InboundRuleSet, aws.ReceiptRule{
		Name:       RuleName(&identity),
		Recipients: []string{identity.Name},
		Bucket:     *region.InboundBucket,
		Prefix:     identity.WorkspaceID.String() + "/",
		TopicARN:   *region.InboundTopicARN,
	}))
}

func (e EnableReceiving) load(ctx context.Context) (models.Identity, models.ConnectionRegion, models.AwsConnection, error) {
	identity, err := model.Find[models.Identity](ctx, e.IdentityID)
	if err != nil {
		return identity, models.ConnectionRegion{}, models.AwsConnection{}, err
	}
	region, err := model.Find[models.ConnectionRegion](ctx, identity.ConnectionRegionID)
	if err != nil {
		return identity, region, models.AwsConnection{}, err
	}
	connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)

	return identity, region, connection, err
}

// RuleName is the receipt rule Sesame keeps for a receiving sub-domain.
func RuleName(identity *models.Identity) string {
	return "sesame-" + strings.ReplaceAll(identity.Name, ".", "-")
}
