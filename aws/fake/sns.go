package fake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/str"

	"app/aws"
)

// Subscription records one SNS HTTPS subscription created against the fake.
type Subscription struct {
	TopicARN    string
	EndpointURL string
}

// TopicARN is the ARN the fake gives a topic in a region.
func TopicARN(region, name string) string {
	return fmt.Sprintf("arn:aws:sns:%s:%s:%s", region, AccountID, name)
}

// Deliver stands in for SNS publishing a notification to a topic, such as CloudFormation posting a custom-resource
// request to Sesame's onboarding topic or SES emitting an inbound receipt.
func (f *AWS) Deliver(region, topic string, message any) aws.SNSMessage {
	msg := aws.SNSMessage{
		Type:             "Notification",
		MessageID:        str.UUID7(),
		TopicARN:         TopicARN(region, topic),
		Message:          string(must(json.Marshal(message))),
		SignatureVersion: "2",
		Signature:        "fake-signature",
		SigningCertURL:   fmt.Sprintf("https://sns.%s.amazonaws.com/fake.pem", region),
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	k := key{region, topic}
	f.notifications[k] = append(f.notifications[k], msg)

	return msg
}

// PopNotifications returns and clears all pending notifications published to a topic in a region.
func (f *AWS) PopNotifications(region, topic string) []aws.SNSMessage {
	f.mu.Lock()
	defer f.mu.Unlock()

	k := key{region, topic}
	pending := slices.Clone(f.notifications[k])
	delete(f.notifications, k)

	return pending
}

// RequeueNotification puts a notification back into pending, standing in for SNS retrying a failed delivery.
func (f *AWS) RequeueNotification(region, topic string, msg aws.SNSMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()

	k := key{region, topic}
	f.notifications[k] = append(f.notifications[k], msg)
}

// Subscriptions returns all HTTPS subscriptions created against the fake.
func (f *AWS) Subscriptions() []Subscription {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.subscriptions)
}

// ConfirmedURLs returns the SubscribeURLs confirmed via ConfirmSubscription.
func (f *AWS) ConfirmedURLs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.confirmedURLs)
}

// UnsubscribedARNs returns the subscription ARNs unsubscribed via Unsubscribe.
func (f *AWS) UnsubscribedARNs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.unsubscribedARNs)
}

// UnsubscribedURLs returns the UnsubscribeURLs fetched via UnsubscribeURL.
func (f *AWS) UnsubscribedURLs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.unsubscribedURLs)
}

func (f *AWS) CreateTopic(ctx context.Context, target aws.Target, name string) (string, error) {
	return TopicARN(target.Region, name), f.call(ctx, "sns:CreateTopic", target)
}

func (f *AWS) OpenTopic(ctx context.Context, target aws.Target, _ string) error {
	return f.call(ctx, "sns:SetTopicAttributes", target)
}

func (f *AWS) SubscribeHTTPS(ctx context.Context, target aws.Target, topicARN, endpointURL string) (string, error) {
	if err := f.call(ctx, "sns:Subscribe", target); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	f.subscriptions = append(f.subscriptions, Subscription{TopicARN: topicARN, EndpointURL: endpointURL})

	return topicARN + ":" + str.UUID7(), nil
}

func (f *AWS) Unsubscribe(ctx context.Context, target aws.Target, subscriptionARN string) error {
	if err := f.call(ctx, "sns:Unsubscribe", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	f.unsubscribedARNs = append(f.unsubscribedARNs, subscriptionARN)

	return nil
}

func (f *AWS) VerifySNS(_ context.Context, message aws.SNSMessage) error {
	if message.Signature == "invalid" {
		return errors.New("invalid SNS signature")
	}

	return nil
}

func (f *AWS) ConfirmSubscription(_ context.Context, subscribeURL string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.confirmedURLs = append(f.confirmedURLs, subscribeURL)

	return nil
}

func (f *AWS) UnsubscribeURL(_ context.Context, unsubscribeURL string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.unsubscribedURLs = append(f.unsubscribedURLs, unsubscribeURL)

	return nil
}
