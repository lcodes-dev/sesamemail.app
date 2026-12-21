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
	inbound = "sesame-inbound"
	ruleSet = "sesame"
)

var inboundPipeline = pipeline{topic: inbound, route: "webhooks.ses.inbound"}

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
			"receiving_status": models.WiringReady,
			"inbound_bucket":   bucket,
			"inbound_rule_set": ruleSet,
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
	bucket := InboundBucket(accountID, at.region)

	return RecordAWSCall(ctx, at.connection.Subject(), "s3:CreateBucket "+bucket+" · "+at.region, func() (string, error) {
		return bucket, at.driver.CreateInboundBucket(ctx, at.target(), bucket, accountID)
	}, NoCallDetail)
}

func (e EnableReceiving) allowSesPublish(ctx context.Context, topicARN string) error {
	_, err := recordRegionCall(ctx, e.loadTarget, "sns:SetTopicAttributes "+inbound, func(at regionTarget) (struct{}, error) {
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

	rules, err := driver.ReceiptRules(ctx, identity.Target(), *region.InboundRuleSet)
	if err != nil {
		return stepError(err)
	}
	if err := ForeignRule(&identity, *region.InboundRuleSet, rules, *region.InboundBucket); err != nil {
		return workflow.Fatal(err)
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

// InboundBucket is where SES stores a region's received email. Every Sesame connected to the account shares it.
func InboundBucket(accountID, region string) string {
	return fmt.Sprintf("sesame-inbound-%s-%s", accountID, region)
}

// ownsRule says whether the rule is the identity's own: it stores email in the inbound bucket under the
// identity's workspace. Rule names only follow the domain, so another Sesame on the same AWS account (a local
// copy of production, say) picks the same name, but never the same workspace.
func ownsRule(identity *models.Identity, rule aws.ReceiptRule, bucket string) bool {
	return bucket != "" && rule.Bucket == bucket && rule.Prefix == identity.WorkspaceID.String()+"/"
}

// ForeignRule refuses to touch a rule of the identity's rule name that isn't Sesame's own.
func ForeignRule(identity *models.Identity, ruleSet string, rules []aws.ReceiptRule, bucket string) error {
	name := RuleName(identity)
	for _, rule := range rules {
		if rule.Name == name && !ownsRule(identity, rule, bucket) {
			return fmt.Errorf("the SES rule set %s already has a rule named %s that this Sesame didn't make, "+
				"maybe another Sesame on the same AWS account. Sesame won't change it", ruleSet, name)
		}
	}

	return nil
}

// ReceivingConflict refuses receiving for the identity when the rule set has a foreign rule of its name, or an
// enabled rule of the account's own that already receives its email.
func ReceivingConflict(identity *models.Identity, ruleSet string, rules []aws.ReceiptRule, bucket string) error {
	if err := ForeignRule(identity, ruleSet, rules, bucket); err != nil {
		return err
	}
	name := RuleName(identity)
	for _, rule := range rules {
		if rule.Name != name && !rule.Disabled && covers(rule.Recipients, identity.Name) {
			return fmt.Errorf("the SES rule %s in rule set %s already receives email for %s. "+
				"Sesame won't add a second rule for it", rule.Name, ruleSet, identity.Name)
		}
	}

	return nil
}

// covers says whether a rule's recipients name the domain itself, an address on it, or a parent domain's
// sub-domains (".example.com"). A rule without recipients catches every domain in the account, but SES still runs
// the other rules after it, so it doesn't stand in the way.
func covers(recipients []string, domain string) bool {
	for _, recipient := range recipients {
		recipient = strings.ToLower(recipient)
		if recipient == domain || strings.HasSuffix(recipient, "@"+domain) ||
			strings.HasPrefix(recipient, ".") && strings.HasSuffix(domain, recipient) {
			return true
		}
	}

	return false
}
