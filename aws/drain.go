package aws

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com"
)

const (
	drainBatch = 10
	drainWait  = 10 * time.Second
)

// ErrLeaveInQueue is what a handler returns for a message it can't handle yet but isn't failing on, so Drain
// leaves it for SQS to deliver again without reporting it.
var ErrLeaveInQueue = errors.New("left in the queue for later")

// Drain long-polls one batch from an SQS queue, hands each message to handle, and deletes the ones handled. A
// message whose handler fails is reported and stays in the queue: SQS delivers it again, and in the end moves it
// to the queue's dead-letter queue. The error is the queue's own, from receiving or deleting.
func Drain(ctx context.Context, driver Driver, target Target, queueURL string, handle func(context.Context, QueueMessage) error) error {
	messages, err := driver.Receive(ctx, target, queueURL, drainBatch, drainWait)
	if err != nil {
		return err
	}

	var handled []string
	for _, message := range messages {
		err := handle(ctx, message)
		switch {
		case err == nil:
			handled = append(handled, message.ReceiptHandle)
		case !errors.Is(err, ErrLeaveInQueue):
			laravel.Report(ctx, fmt.Errorf("handle message %s from %s in %s: %w", message.MessageID, queueURL, target.Region, err))
		}
	}
	if len(handled) == 0 {
		return nil
	}

	return driver.Delete(ctx, target, queueURL, handled)
}
