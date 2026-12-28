package fake

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/str"

	"app/aws"
)

// ReceiveEmail stands in for someone emailing recipient: SES receives it when a receipt rule covers the
// recipient's domain, as the real one would once its MX points at SES. Headers like X-Fake-Spam: yes pick the
// verdicts.
func (f *AWS) ReceiveEmail(region, recipient, raw string) bool {
	message, ok := f.StoreEmail(region, recipient, raw, time.Now())
	if ok {
		f.Deliver(region, inbound, message)
	}

	return ok
}

// StoreEmail puts an email in its bucket as SES does, without telling Sesame: it returns the notification SES would
// have sent.
func (f *AWS) StoreEmail(region, recipient, raw string, at time.Time) (map[string]any, bool) {
	_, domain, _ := strings.Cut(strings.ToLower(recipient), "@")
	rule, ok := f.ruleFor(region, domain)
	if !ok {
		return nil, false
	}

	objectKey := rule.Prefix + str.UUID7()
	f.mu.Lock()
	f.objects[key{rule.Bucket, objectKey}] = object{[]byte(raw), at}
	f.mu.Unlock()
	verdict := func(header string) map[string]any {
		if strings.Contains(raw, header) {
			return map[string]any{"status": "FAIL"}
		}
		return map[string]any{"status": "PASS"}
	}

	return map[string]any{
		"notificationType": "Received",
		"receipt": map[string]any{
			"recipients":   []string{recipient},
			"spamVerdict":  verdict("X-Fake-Spam:"),
			"virusVerdict": verdict("X-Fake-Virus:"),
			"spfVerdict":   verdict("X-Fake-Spf-Fail:"),
			"dkimVerdict":  verdict("X-Fake-Dkim-Fail:"),
			"dmarcVerdict": verdict("X-Fake-Dmarc-Fail:"),
			"action":       map[string]any{"type": "S3", "topicArn": rule.TopicARN, "bucketName": rule.Bucket, "objectKey": objectKey},
		},
		"mail": map[string]any{"messageId": str.UUID7(), "destination": []string{recipient}},
	}, true
}

func (f *AWS) ruleFor(region, domain string) (aws.ReceiptRule, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	set, ok := f.activeRuleSets[region]
	if !ok {
		return aws.ReceiptRule{}, false
	}
	for _, rule := range f.receiptRules[key{region, set}] {
		if !rule.Disabled && slices.Contains(rule.Recipients, domain) {
			return rule, true
		}
	}

	return aws.ReceiptRule{}, false
}

// ReceiptRule is the rule of that name in the region's active rule set.
func (f *AWS) ReceiptRule(region, name string) (aws.ReceiptRule, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, rule := range f.receiptRules[key{region, f.activeRuleSets[region]}] {
		if rule.Name == name {
			return rule, true
		}
	}

	return aws.ReceiptRule{}, false
}

// WithActiveRuleSet stands in for an account that already received email with a rule set of its own.
func (f *AWS) WithActiveRuleSet(region, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.activeRuleSets[region] = name
}

func (f *AWS) CreateInboundBucket(ctx context.Context, target aws.Target, _, _ string) error {
	return f.call(ctx, "s3:CreateBucket", target)
}

func (f *AWS) KeepInboundMail(ctx context.Context, target aws.Target, bucket string, days int) error {
	if err := f.call(ctx, "s3:PutLifecycleConfiguration", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	f.keepDays[bucket] = days

	return nil
}

// KeepsInboundMail is how many days the bucket keeps received email.
func (f *AWS) KeepsInboundMail(bucket string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.keepDays[bucket]
}

// ExpireInboundMail empties every bucket, as its lifecycle rule would in time.
func (f *AWS) ExpireInboundMail() {
	f.mu.Lock()
	defer f.mu.Unlock()

	clear(f.objects)
}

func (f *AWS) InboundObjects(ctx context.Context, target aws.Target, bucket, prefix string, since time.Time) ([]aws.StoredObject, error) {
	if err := f.call(ctx, "s3:ListBucket", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	var objects []aws.StoredObject
	for at, object := range f.objects {
		if at.region == bucket && strings.HasPrefix(at.name, prefix) && object.storedAt.After(since) {
			objects = append(objects, aws.StoredObject{Key: at.name, StoredAt: object.storedAt})
		}
	}

	return objects, nil
}

func (f *AWS) AllowSesPublish(ctx context.Context, target aws.Target, _, _ string) error {
	return f.call(ctx, "sns:SetTopicAttributes", target)
}

func (f *AWS) ActiveRuleSet(ctx context.Context, target aws.Target) (string, error) {
	if err := f.call(ctx, "ses:DescribeActiveReceiptRuleSet", target); err != nil {
		return "", err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.activeRuleSets[target.Region], nil
}

func (f *AWS) ActivateRuleSet(ctx context.Context, target aws.Target, name string) error {
	if err := f.call(ctx, "ses:SetActiveReceiptRuleSet", target); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.activeRuleSets[target.Region] = name

	return nil
}

// WithReceiptRule stands in for a rule someone else made: the account's own, or another Sesame's.
func (f *AWS) WithReceiptRule(region, ruleSet string, rule aws.ReceiptRule) {
	f.mu.Lock()
	defer f.mu.Unlock()

	set := key{region, ruleSet}
	f.receiptRules[set] = append(f.receiptRules[set], rule)
}

func (f *AWS) ReceiptRules(ctx context.Context, target aws.Target, ruleSet string) ([]aws.ReceiptRule, error) {
	if err := f.call(ctx, "ses:DescribeReceiptRuleSet", target); err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.receiptRules[key{target.Region, ruleSet}]), nil
}

func (f *AWS) PutReceiptRule(ctx context.Context, target aws.Target, ruleSet string, rule aws.ReceiptRule) error {
	if err := f.call(ctx, "ses:CreateReceiptRule", target); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	set := key{target.Region, ruleSet}
	f.receiptRules[set] = append(slices.DeleteFunc(f.receiptRules[set], func(existing aws.ReceiptRule) bool {
		return existing.Name == rule.Name
	}), rule)

	return nil
}

func (f *AWS) DeleteReceiptRule(ctx context.Context, target aws.Target, ruleSet, name string) error {
	if err := f.call(ctx, "ses:DeleteReceiptRule", target); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	set := key{target.Region, ruleSet}
	f.receiptRules[set] = slices.DeleteFunc(f.receiptRules[set], func(rule aws.ReceiptRule) bool { return rule.Name == name })

	return nil
}

func (f *AWS) InboundObject(ctx context.Context, target aws.Target, bucket, objectKey string) ([]byte, error) {
	if err := f.call(ctx, "s3:GetObject", target); err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	object, ok := f.objects[key{bucket, objectKey}]
	if !ok {
		return nil, aws.ErrObjectGone
	}

	return object.body, nil
}
