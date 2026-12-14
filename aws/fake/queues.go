package fake

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/str"

	"app/aws"
)

type inFlight struct {
	queueURL string
	message  aws.QueueMessage
	received time.Time
}

// QueueURL is where the fake keeps a queue's messages.
func QueueURL(region, name string) string {
	return fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/%s", region, AccountID, name)
}

// Deliver stands in for SNS delivering a message to one of this account's queues, such as CloudFormation
// posting a custom-resource request to Sesame's onboarding topic.
func (f *AWS) Deliver(region, queue string, message any) {
	body := map[string]any{
		"Type":      "Notification",
		"MessageId": str.UUID7(),
		"TopicArn":  fmt.Sprintf("arn:aws:sns:%s:%s:%s", region, AccountID, queue),
		"Message":   string(must(json.Marshal(message))),
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	url := QueueURL(region, queue)
	f.queues[url] = append(f.queues[url], aws.QueueMessage{MessageID: str.UUID7(), Body: string(must(json.Marshal(body)))})
}

func (f *AWS) CreateTopic(ctx context.Context, target aws.Target, name string) (string, error) {
	return fmt.Sprintf("arn:aws:sns:%s:%s:%s", target.Region, AccountID, name), f.call(ctx, "sns:CreateTopic", target)
}

func (f *AWS) OpenTopic(ctx context.Context, target aws.Target, _ string) error {
	return f.call(ctx, "sns:SetTopicAttributes", target)
}

func (f *AWS) CreateQueue(ctx context.Context, target aws.Target, queue aws.QueueSpec) (aws.QueueRef, error) {
	return aws.QueueRef{
		URL: QueueURL(target.Region, queue.Name),
		ARN: fmt.Sprintf("arn:aws:sqs:%s:%s:%s", target.Region, AccountID, queue.Name),
	}, f.call(ctx, "sqs:CreateQueue", target)
}

func (f *AWS) Subscribe(ctx context.Context, target aws.Target, topicARN, _ string) (string, error) {
	return topicARN + ":" + str.UUID7(), f.call(ctx, "sns:Subscribe", target)
}

func (f *AWS) Receive(ctx context.Context, target aws.Target, queueURL string, max int, _ time.Duration) ([]aws.QueueMessage, error) {
	if err := f.call(ctx, "sqs:ReceiveMessage", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := date.Now(ctx)
	for handle, message := range f.inFlight {
		if now.Sub(message.received) >= visibilityTimeout {
			delete(f.inFlight, handle)
			f.queues[message.queueURL] = append(f.queues[message.queueURL], message.message)
		}
	}

	queue := f.queues[queueURL]
	messages := slices.Clone(queue[:min(max, len(queue))])
	f.queues[queueURL] = queue[len(messages):]

	for i := range messages {
		messages[i].ReceiptHandle = str.Random(32)
		f.inFlight[messages[i].ReceiptHandle] = inFlight{queueURL: queueURL, message: messages[i], received: now}
	}

	return messages, nil
}

func (f *AWS) Depth(ctx context.Context, target aws.Target, queueURL string) (int64, error) {
	if err := f.call(ctx, "sqs:GetQueueAttributes", target); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	return int64(len(f.queues[queueURL])), nil
}

func (f *AWS) Redrive(ctx context.Context, target aws.Target, _ string) error {
	return f.call(ctx, "sqs:StartMessageMoveTask", target)
}

func (f *AWS) Delete(ctx context.Context, target aws.Target, _ string, receiptHandles []string) error {
	if err := f.call(ctx, "sqs:DeleteMessageBatch", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, handle := range receiptHandles {
		delete(f.inFlight, handle)
	}

	return nil
}
