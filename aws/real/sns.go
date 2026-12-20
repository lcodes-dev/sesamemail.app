package real

import (
	"context"
	"encoding/json"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"

	"app/aws"
)

func (a *AWS) CreateTopic(ctx context.Context, target aws.Target, name string) (string, error) {
	client, err := a.sns(ctx, target)
	if err != nil {
		return "", err
	}
	topic, err := client.CreateTopic(ctx, &sns.CreateTopicInput{Name: &name})
	if err != nil {
		return "", failure("sns:CreateTopic", err)
	}

	return awssdk.ToString(topic.TopicArn), nil
}

func (a *AWS) OpenTopic(ctx context.Context, target aws.Target, topicARN string) error {
	return a.setTopicPolicy(ctx, target, topicARN, map[string]any{
		"Sid":       "AnyStackMayReport",
		"Effect":    "Allow",
		"Principal": "*",
		"Action":    "sns:Publish",
		"Resource":  topicARN,
	})
}

func (a *AWS) setTopicPolicy(ctx context.Context, target aws.Target, topicARN string, statement map[string]any) error {
	client, err := a.sns(ctx, target)
	if err != nil {
		return err
	}
	policy, err := json.Marshal(map[string]any{
		"Version":   "2012-10-17",
		"Statement": []map[string]any{statement},
	})
	if err != nil {
		return err
	}
	_, err = client.SetTopicAttributes(ctx, &sns.SetTopicAttributesInput{
		TopicArn:       &topicARN,
		AttributeName:  awssdk.String("Policy"),
		AttributeValue: awssdk.String(string(policy)),
	})
	if err != nil {
		return failure("sns:SetTopicAttributes", err)
	}

	return nil
}

func (a *AWS) SubscribeHTTPS(ctx context.Context, target aws.Target, topicARN, endpointURL string) (string, error) {
	client, err := a.sns(ctx, target)
	if err != nil {
		return "", err
	}
	protocol := "https"
	if strings.HasPrefix(endpointURL, "http://") {
		protocol = "http"
	}
	subscription, err := client.Subscribe(ctx, &sns.SubscribeInput{
		TopicArn:              &topicARN,
		Protocol:              &protocol,
		Endpoint:              &endpointURL,
		ReturnSubscriptionArn: true,
	})
	if err != nil {
		return "", failure("sns:Subscribe", err)
	}

	return awssdk.ToString(subscription.SubscriptionArn), nil
}

func (a *AWS) Unsubscribe(ctx context.Context, target aws.Target, subscriptionARN string) error {
	if !strings.HasPrefix(subscriptionARN, "arn:") {
		return nil
	}
	client, err := a.sns(ctx, target)
	if err != nil {
		return err
	}
	if _, err := client.Unsubscribe(ctx, &sns.UnsubscribeInput{SubscriptionArn: &subscriptionARN}); err != nil {
		return failure("sns:Unsubscribe", err)
	}

	return nil
}

func (a *AWS) VerifySNS(ctx context.Context, message aws.SNSMessage) error {
	return aws.VerifySNSMessage(ctx, message)
}

func (a *AWS) ConfirmSubscription(ctx context.Context, subscribeURL string) error {
	return aws.ConfirmSNSSubscription(ctx, subscribeURL)
}

func (a *AWS) UnsubscribeURL(ctx context.Context, unsubscribeURL string) error {
	return aws.UnsubscribeSNS(ctx, unsubscribeURL)
}
