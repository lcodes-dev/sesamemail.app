package real

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"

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
	client, err := a.sns(ctx, target)
	if err != nil {
		return err
	}
	policy, err := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{{
			"Sid":       "AnyStackMayReport",
			"Effect":    "Allow",
			"Principal": "*",
			"Action":    "sns:Publish",
			"Resource":  topicARN,
		}},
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

func (a *AWS) CreateQueue(ctx context.Context, target aws.Target, queue aws.QueueSpec) (aws.QueueRef, error) {
	client, err := a.sqs(ctx, target)
	if err != nil {
		return aws.QueueRef{}, err
	}
	attributes := map[string]string{}
	if queue.PublisherTopicARN != "" {
		policy, err := json.Marshal(map[string]any{
			"Version": "2012-10-17",
			"Statement": []map[string]any{{
				"Effect":    "Allow",
				"Principal": map[string]string{"Service": "sns.amazonaws.com"},
				"Action":    "sqs:SendMessage",
				"Resource":  "*",
				"Condition": map[string]any{"ArnEquals": map[string]string{"aws:SourceArn": queue.PublisherTopicARN}},
			}},
		})
		if err != nil {
			return aws.QueueRef{}, err
		}
		attributes[string(sqstypes.QueueAttributeNamePolicy)] = string(policy)
	}
	if queue.DeadLetterARN != "" {
		redrive, err := json.Marshal(map[string]any{"deadLetterTargetArn": queue.DeadLetterARN, "maxReceiveCount": 5})
		if err != nil {
			return aws.QueueRef{}, err
		}
		attributes[string(sqstypes.QueueAttributeNameRedrivePolicy)] = string(redrive)
	}

	var url string
	created, err := client.CreateQueue(ctx, &sqs.CreateQueueInput{QueueName: &queue.Name, Attributes: maps.Clone(attributes)})
	switch {
	case err == nil:
		url = awssdk.ToString(created.QueueUrl)
	// An existing queue with other attributes: ours by name, so bring it up to date.
	case hasCode(err, "QueueAlreadyExists", "QueueNameExists"):
		existing, err := client.GetQueueUrl(ctx, &sqs.GetQueueUrlInput{QueueName: &queue.Name})
		if err != nil {
			return aws.QueueRef{}, failure("sqs:GetQueueUrl", err)
		}
		url = awssdk.ToString(existing.QueueUrl)
		if _, err := client.SetQueueAttributes(ctx, &sqs.SetQueueAttributesInput{QueueUrl: &url, Attributes: attributes}); err != nil {
			return aws.QueueRef{}, failure("sqs:SetQueueAttributes", err)
		}
	default:
		return aws.QueueRef{}, failure("sqs:CreateQueue", err)
	}

	found, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       &url,
		AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameQueueArn},
	})
	if err != nil {
		return aws.QueueRef{}, failure("sqs:GetQueueAttributes", err)
	}

	return aws.QueueRef{URL: url, ARN: found.Attributes[string(sqstypes.QueueAttributeNameQueueArn)]}, nil
}

func (a *AWS) Subscribe(ctx context.Context, target aws.Target, topicARN, queueARN string) (string, error) {
	client, err := a.sns(ctx, target)
	if err != nil {
		return "", err
	}
	subscription, err := client.Subscribe(ctx, &sns.SubscribeInput{
		TopicArn:              &topicARN,
		Protocol:              awssdk.String("sqs"),
		Endpoint:              &queueARN,
		ReturnSubscriptionArn: true,
	})
	if err != nil {
		return "", failure("sns:Subscribe", err)
	}

	return awssdk.ToString(subscription.SubscriptionArn), nil
}

func (a *AWS) Receive(ctx context.Context, target aws.Target, queueURL string, limit int, wait time.Duration) ([]aws.QueueMessage, error) {
	client, err := a.sqs(ctx, target)
	if err != nil {
		return nil, err
	}
	received, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            &queueURL,
		MaxNumberOfMessages: int32(min(max(limit, 1), 10)),
		WaitTimeSeconds:     int32(min(wait/time.Second, 20)),
	})
	if err != nil {
		return nil, failure("sqs:ReceiveMessage", err)
	}

	messages := make([]aws.QueueMessage, len(received.Messages))
	for i, message := range received.Messages {
		messages[i] = aws.QueueMessage{
			MessageID:     awssdk.ToString(message.MessageId),
			ReceiptHandle: awssdk.ToString(message.ReceiptHandle),
			Body:          awssdk.ToString(message.Body),
		}
	}

	return messages, nil
}

func (a *AWS) Delete(ctx context.Context, target aws.Target, queueURL string, receiptHandles []string) error {
	client, err := a.sqs(ctx, target)
	if err != nil {
		return err
	}
	for batch := range slices.Chunk(receiptHandles, 10) {
		entries := make([]sqstypes.DeleteMessageBatchRequestEntry, len(batch))
		for i, handle := range batch {
			entries[i] = sqstypes.DeleteMessageBatchRequestEntry{Id: awssdk.String(strconv.Itoa(i)), ReceiptHandle: &handle}
		}
		out, err := client.DeleteMessageBatch(ctx, &sqs.DeleteMessageBatchInput{QueueUrl: &queueURL, Entries: entries})
		if err != nil {
			return failure("sqs:DeleteMessageBatch", err)
		}
		if len(out.Failed) > 0 {
			first := out.Failed[0]
			return fmt.Errorf("sqs:DeleteMessageBatch: %d failed (%s: %s)",
				len(out.Failed), awssdk.ToString(first.Code), awssdk.ToString(first.Message))
		}
	}

	return nil
}

func (a *AWS) Depth(ctx context.Context, target aws.Target, queueURL string) (int64, error) {
	client, err := a.sqs(ctx, target)
	if err != nil {
		return 0, err
	}
	found, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       &queueURL,
		AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameApproximateNumberOfMessages},
	})
	if err != nil {
		return 0, failure("sqs:GetQueueAttributes", err)
	}
	depth, _ := strconv.ParseInt(found.Attributes[string(sqstypes.QueueAttributeNameApproximateNumberOfMessages)], 10, 64)

	return depth, nil
}

func (a *AWS) Redrive(ctx context.Context, target aws.Target, deadLetterARN string) error {
	client, err := a.sqs(ctx, target)
	if err != nil {
		return err
	}
	if _, err := client.StartMessageMoveTask(ctx, &sqs.StartMessageMoveTaskInput{SourceArn: &deadLetterARN}); err != nil {
		return failure("sqs:StartMessageMoveTask", err)
	}

	return nil
}
