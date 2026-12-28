package real

import (
	"context"
	"encoding/json"
	"io"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	sestypes "github.com/aws/aws-sdk-go-v2/service/ses/types"

	"app/aws"
)

func (a *AWS) receipts(ctx context.Context, target aws.Target) (*ses.Client, error) {
	if err := a.throttle(ctx, target); err != nil {
		return nil, err
	}
	cfg, err := a.config(ctx, target)

	return ses.NewFromConfig(cfg), err
}

func (a *AWS) s3(ctx context.Context, target aws.Target) (*s3.Client, error) {
	cfg, err := a.config(ctx, target)

	return s3.NewFromConfig(cfg), err
}

func (a *AWS) CreateInboundBucket(ctx context.Context, target aws.Target, bucket, accountID string) error {
	client, err := a.s3(ctx, target)
	if err != nil {
		return err
	}
	input := &s3.CreateBucketInput{Bucket: &bucket}
	if target.Region != "us-east-1" {
		input.CreateBucketConfiguration = &s3types.CreateBucketConfiguration{
			LocationConstraint: s3types.BucketLocationConstraint(target.Region),
		}
	}
	if _, err := client.CreateBucket(ctx, input); err != nil && !hasCode(err, "BucketAlreadyOwnedByYou") {
		return failure("s3:CreateBucket", err)
	}

	_, err = client.PutPublicAccessBlock(ctx, &s3.PutPublicAccessBlockInput{
		Bucket: &bucket,
		PublicAccessBlockConfiguration: &s3types.PublicAccessBlockConfiguration{
			BlockPublicAcls:       awssdk.Bool(true),
			IgnorePublicAcls:      awssdk.Bool(true),
			BlockPublicPolicy:     awssdk.Bool(true),
			RestrictPublicBuckets: awssdk.Bool(true),
		},
	})
	if err != nil {
		return failure("s3:PutBucketPublicAccessBlock", err)
	}

	policy, err := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{{
			"Sid":       "SesMayStoreReceivedMail",
			"Effect":    "Allow",
			"Principal": map[string]string{"Service": "ses.amazonaws.com"},
			"Action":    "s3:PutObject",
			"Resource":  "arn:aws:s3:::" + bucket + "/*",
			"Condition": map[string]any{"StringEquals": map[string]string{"aws:SourceAccount": accountID}},
		}},
	})
	if err != nil {
		return err
	}
	if _, err := client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{Bucket: &bucket, Policy: awssdk.String(string(policy))}); err != nil {
		return failure("s3:PutBucketPolicy", err)
	}

	return nil
}

func (a *AWS) KeepInboundMail(ctx context.Context, target aws.Target, bucket string, days int) error {
	client, err := a.s3(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.PutBucketLifecycleConfiguration(ctx, &s3.PutBucketLifecycleConfigurationInput{
		Bucket: &bucket,
		LifecycleConfiguration: &s3types.BucketLifecycleConfiguration{
			Rules: []s3types.LifecycleRule{{
				ID:         awssdk.String("expire-inbound-mail"),
				Status:     s3types.ExpirationStatusEnabled,
				Filter:     &s3types.LifecycleRuleFilter{},
				Expiration: &s3types.LifecycleExpiration{Days: awssdk.Int32(int32(days))},
			}},
		},
	})
	if err != nil {
		return failure("s3:PutLifecycleConfiguration", err)
	}

	return nil
}

func (a *AWS) AllowSesPublish(ctx context.Context, target aws.Target, topicARN, accountID string) error {
	return a.setTopicPolicy(ctx, target, topicARN, map[string]any{
		"Sid":       "SesMayNotify",
		"Effect":    "Allow",
		"Principal": map[string]string{"Service": "ses.amazonaws.com"},
		"Action":    "sns:Publish",
		"Resource":  topicARN,
		"Condition": map[string]any{"StringEquals": map[string]string{"aws:SourceAccount": accountID}},
	})
}

func (a *AWS) ActiveRuleSet(ctx context.Context, target aws.Target) (string, error) {
	client, err := a.receipts(ctx, target)
	if err != nil {
		return "", err
	}
	active, err := client.DescribeActiveReceiptRuleSet(ctx, &ses.DescribeActiveReceiptRuleSetInput{})
	if err != nil {
		return "", failure("ses:DescribeActiveReceiptRuleSet", err)
	}
	if active.Metadata == nil {
		return "", nil
	}

	return awssdk.ToString(active.Metadata.Name), nil
}

func (a *AWS) ActivateRuleSet(ctx context.Context, target aws.Target, name string) error {
	client, err := a.receipts(ctx, target)
	if err != nil {
		return err
	}
	if _, err := client.CreateReceiptRuleSet(ctx, &ses.CreateReceiptRuleSetInput{RuleSetName: &name}); err != nil && !hasCode(err, "AlreadyExists") {
		return failure("ses:CreateReceiptRuleSet", err)
	}
	if _, err := client.SetActiveReceiptRuleSet(ctx, &ses.SetActiveReceiptRuleSetInput{RuleSetName: &name}); err != nil {
		return failure("ses:SetActiveReceiptRuleSet", err)
	}

	return nil
}

func (a *AWS) ReceiptRules(ctx context.Context, target aws.Target, ruleSet string) ([]aws.ReceiptRule, error) {
	client, err := a.receipts(ctx, target)
	if err != nil {
		return nil, err
	}
	described, err := client.DescribeReceiptRuleSet(ctx, &ses.DescribeReceiptRuleSetInput{RuleSetName: &ruleSet})
	if hasCode(err, "RuleSetDoesNotExist") {
		return nil, nil
	}
	if err != nil {
		return nil, failure("ses:DescribeReceiptRuleSet", err)
	}

	rules := make([]aws.ReceiptRule, len(described.Rules))
	for i, rule := range described.Rules {
		rules[i] = aws.ReceiptRule{Name: awssdk.ToString(rule.Name), Recipients: rule.Recipients, Disabled: !rule.Enabled}
		for _, action := range rule.Actions {
			if action.S3Action != nil {
				rules[i].Bucket = awssdk.ToString(action.S3Action.BucketName)
				rules[i].Prefix = awssdk.ToString(action.S3Action.ObjectKeyPrefix)
				rules[i].TopicARN = awssdk.ToString(action.S3Action.TopicArn)
				break
			}
		}
	}

	return rules, nil
}

func (a *AWS) PutReceiptRule(ctx context.Context, target aws.Target, ruleSet string, rule aws.ReceiptRule) error {
	client, err := a.receipts(ctx, target)
	if err != nil {
		return err
	}
	receiptRule := &sestypes.ReceiptRule{
		Name:        &rule.Name,
		Enabled:     !rule.Disabled,
		ScanEnabled: true,
		TlsPolicy:   sestypes.TlsPolicyRequire,
		Recipients:  rule.Recipients,
		Actions: []sestypes.ReceiptAction{{S3Action: &sestypes.S3Action{
			BucketName:      &rule.Bucket,
			ObjectKeyPrefix: &rule.Prefix,
			TopicArn:        &rule.TopicARN,
		}}},
	}

	_, err = client.CreateReceiptRule(ctx, &ses.CreateReceiptRuleInput{RuleSetName: &ruleSet, Rule: receiptRule})
	if hasCode(err, "AlreadyExists") {
		if _, err := client.UpdateReceiptRule(ctx, &ses.UpdateReceiptRuleInput{RuleSetName: &ruleSet, Rule: receiptRule}); err != nil {
			return failure("ses:UpdateReceiptRule", err)
		}
		return nil
	}
	if err != nil {
		return failure("ses:CreateReceiptRule", err)
	}

	return nil
}

func (a *AWS) DeleteReceiptRule(ctx context.Context, target aws.Target, ruleSet, name string) error {
	client, err := a.receipts(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.DeleteReceiptRule(ctx, &ses.DeleteReceiptRuleInput{RuleSetName: &ruleSet, RuleName: &name})
	if err != nil && !hasCode(err, "RuleSetDoesNotExist", "RuleDoesNotExist") {
		return failure("ses:DeleteReceiptRule", err)
	}

	return nil
}

func (a *AWS) InboundObject(ctx context.Context, target aws.Target, bucket, key string) ([]byte, error) {
	client, err := a.s3(ctx, target)
	if err != nil {
		return nil, err
	}
	object, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: &key})
	if hasCode(err, "NoSuchKey") {
		return nil, aws.ErrObjectGone
	}
	if err != nil {
		return nil, failure("s3:GetObject", err)
	}
	defer object.Body.Close()

	return io.ReadAll(object.Body)
}

func (a *AWS) InboundObjects(ctx context.Context, target aws.Target, bucket, prefix string, since time.Time) ([]aws.StoredObject, error) {
	client, err := a.s3(ctx, target)
	if err != nil {
		return nil, err
	}
	var objects []aws.StoredObject
	pages := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{Bucket: &bucket, Prefix: &prefix})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, failure("s3:ListBucket", err)
		}
		for _, object := range page.Contents {
			if at := awssdk.ToTime(object.LastModified); at.After(since) {
				objects = append(objects, aws.StoredObject{Key: awssdk.ToString(object.Key), StoredAt: at})
			}
		}
	}

	return objects, nil
}
