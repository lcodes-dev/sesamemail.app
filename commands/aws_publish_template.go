package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/storage"

	"app/aws"
	"app/aws/iam"
	"app/onboarding"
	"app/services"
)

// AwsPublishTemplate publishes the CloudFormation template that "Open the AWS console" links to, and sets up the
// topic its stacks report back to. The bucket's policy must make the template object publicly readable.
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

	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	target := aws.Workload(setup.Region)
	topicARN, err := driver.CreateTopic(ctx, target, onboarding.Topic)
	if err != nil {
		return err
	}
	if err := driver.OpenTopic(ctx, target, topicARN); err != nil {
		return err
	}
	callbacks, err := driver.CreateQueue(ctx, target, aws.QueueSpec{Name: onboarding.Topic, PublisherTopicARN: topicARN})
	if err != nil {
		return err
	}
	if _, err := driver.Subscribe(ctx, target, topicARN, callbacks.ARN); err != nil {
		return err
	}

	c.Line("Published " + setup.TemplateURL)
	c.Line("Stacks report to " + topicARN)

	return nil
}
