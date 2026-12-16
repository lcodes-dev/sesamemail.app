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

	"app/aws"
	"app/models"
	"app/services"
)

const (
	Inbound = "sesame-inbound"
	ruleSet = "sesame"
)

var inboundPipeline = pipeline{topic: Inbound, route: "webhooks.ses.inbound"}

// EnableReceiving receives email for a receiving sub-domain: it wires the region for receiving once (bucket,
// SNS topic subscribed to Sesame's HTTPS webhook, and an active rule set), then adds the sub-domain's receipt rule.
type EnableReceiving struct {
	IdentityID uuid.UUID `json:"identity_id"`
}

func (EnableReceiving) WorkflowName() string { return "aws.enable_receiving" }

func (e EnableReceiving) Key() string { return "aws.enable_receiving." + e.IdentityID.String() }

func (e EnableReceiving) Handle(run *workflow.Run) error {
	throttled := workflow.Tries(aws.ThrottledStepTries)
	ready, err := run.Step("check region", e.regionReceives)
	if err != nil {
		return err
	}
	if !ready {
		if err := e.wireRegion(run); err != nil {
			return err
		}
	}

	return run.Do("add receipt rule", e.addRule, throttled)
}

// wireRegion sets the region up for receiving once: a bucket SES stores email in, the inbound pipeline it reports
// each email to, and an active rule set.
func (e EnableReceiving) wireRegion(run *workflow.Run) error {
	bucket, err := run.Step("create bucket", e.createBucket)
	if err != nil {
		return err
	}
	wired, err := inboundPipeline.wire(run, e.loadTarget, e.saveInboundTopic)
	if err != nil {
		return err
	}
	if err := run.Do("allow SES to publish", func(ctx context.Context) error { return e.allowSesPublish(ctx, wired.TopicARN) }); err != nil {
		return err
	}
	ruleSet, err := run.Step("activate rule set", e.activateRuleSet, workflow.Tries(aws.ThrottledStepTries))
	if err != nil {
		return err
	}

	return run.Do("mark receiving", func(ctx context.Context) error {
		_, region, _, err := e.load(ctx)
		if err != nil {
			return err
		}
		return model.Update(ctx, &region, db.Values{
			"receiving_status":  models.WiringReady,
			"inbound_bucket":    bucket,
			"inbound_rule_set":  ruleSet,
			"inbound_topic_arn": wired.TopicARN,
		})
	})
}

func (e EnableReceiving) Failed(ctx context.Context, err error) error {
	_, region, _, findErr := e.load(ctx)
	if findErr != nil {
		return ignoreNotFound(findErr)
	}
	if region.ReceivingStatus != nil && *region.ReceivingStatus == models.WiringReady {
		return nil
	}

	return model.Update(ctx, &region, db.Values{"receiving_status": models.WiringFailed, "receiving_error": failureMessage(err)})
}

// regionReceives says whether the region is already set up for receiving, and marks it pending if it isn't.
func (e EnableReceiving) regionReceives(ctx context.Context) (bool, error) {
	_, region, _, err := e.load(ctx)
	if err != nil {
		return false, err
	}
	if region.ReceivingStatus != nil && *region.ReceivingStatus == models.WiringReady {
		return true, nil
	}

	return false, model.Update(ctx, &region, db.Values{"receiving_status": models.WiringPending, "receiving_error": nil})
}

func (e EnableReceiving) loadTarget(ctx context.Context) (regionTarget, error) {
	_, region, connection, err := e.load(ctx)
	if err != nil {
		return regionTarget{}, err
	}
	driver, err := services.From(ctx).AWS()

	return regionTarget{connection: connection, regionID: region.ID, region: region.Region, driver: driver}, err
}

func (e EnableReceiving) saveInboundTopic(ctx context.Context, topicARN string) error {
	_, region, _, err := e.load(ctx)
	if err != nil {
		return err
	}

	return model.Update(ctx, &region, db.Values{"inbound_topic_arn": topicARN})
}

func (e EnableReceiving) createBucket(ctx context.Context) (string, error) {
	at, err := e.loadTarget(ctx)
	if err != nil {
		return "", err
	}
	accountID := accountIDOf(&at.connection)
	bucket := fmt.Sprintf("sesame-inbound-%s-%s", accountID, at.region)

	return RecordAWSCall(ctx, at.connection.Subject(), "s3:CreateBucket "+bucket+" · "+at.region, func() (string, error) {
		return bucket, at.driver.CreateInboundBucket(ctx, at.target(), bucket, accountID)
	}, NoCallDetail)
}

func (e EnableReceiving) allowSesPublish(ctx context.Context, topicARN string) error {
	_, err := recordRegionCall(ctx, e.loadTarget, "sns:SetTopicAttributes "+Inbound, func(at regionTarget) (struct{}, error) {
		return withoutResult(at.driver.AllowSesPublish(ctx, at.target(), topicARN, accountIDOf(&at.connection)))
	})

	return err
}

func accountIDOf(connection *models.AwsConnection) string {
	if connection.AccountID == nil {
		return ""
	}

	return *connection.AccountID
}

// activateRuleSet keeps a rule set the account already receives with, and activates Sesame's own otherwise.
func (e EnableReceiving) activateRuleSet(ctx context.Context) (string, error) {
	return recordRegionCall(ctx, e.loadTarget, "ses:SetActiveReceiptRuleSet", func(at regionTarget) (string, error) {
		active, err := at.driver.ActiveRuleSet(ctx, at.target())
		if err != nil || active != "" {
			return active, err
		}
		return ruleSet, at.driver.ActivateRuleSet(ctx, at.target(), ruleSet)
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

	return stepError(driver.PutReceiptRule(ctx, identity.Target(), *region.InboundRuleSet, aws.ReceiptRule{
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
