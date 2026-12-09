package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/storage"

	"app/internal/aws"
	"app/internal/aws/iam"
	"app/internal/onboarding"
	"app/services"
)

// AwsPublishTemplate publishes the CloudFormation template that "Open the AWS console" links to, and sets up the
// topic its stacks report back to in every offered region. The bucket's policy must make the template object
// publicly readable.
type AwsPublishTemplate struct{}

func (*AwsPublishTemplate) Name() string { return "aws:publish-template" }
func (*AwsPublishTemplate) Description() string {
	return "Publish the CloudFormation template for one-click AWS connections, and the topic its stacks report to"
}

func (*AwsPublishTemplate) Run(ctx context.Context, c *console.Console) error {
	setup, err := onboarding.OfServer(ctx)
	if err != nil {
		return err
	}
	if setup == nil {
		c.Errorf("Set AWS_TEMPLATE_BUCKET and give this server AWS credentials of its own first.")
		return console.Exit(1)
	}

	template := iam.CloudFormationTemplate(iam.Partition(setup.Principal), "", "", "")
	if err := storage.Use("aws_templates").Put(ctx, iam.TemplateName(), []byte(template)); err != nil {
		return err
	}

	c.Line("Published " + setup.TemplateURL)

	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	for _, region := range setup.Regions {
		topicARN, err := openCallbacks(ctx, driver, aws.Workload(region))
		if err != nil {
			return err
		}
		c.Line("Stacks in " + region + " report to " + topicARN)
	}

	return nil
}

func openCallbacks(ctx context.Context, driver aws.Driver, target aws.Target) (string, error) {
	topicARN, err := driver.CreateTopic(ctx, target, onboarding.Topic)
	if err != nil {
		return "", err
	}
	if err := driver.OpenTopic(ctx, target, topicARN); err != nil {
		return "", err
	}
	callbacks, err := driver.CreateQueue(ctx, target, aws.QueueSpec{Name: onboarding.Topic, PublisherTopicARN: topicARN})
	if err != nil {
		return "", err
	}
	_, err = driver.Subscribe(ctx, target, topicARN, callbacks.ARN)

	return topicARN, err
}
