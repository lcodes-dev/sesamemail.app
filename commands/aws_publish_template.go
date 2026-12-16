package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/storage"
	"go.laravel.com/urls"

	"app/aws"
	"app/aws/iam"
	"app/onboarding"
	"app/services"
)

// AwsPublishTemplate publishes the CloudFormation template that "Open the AWS console" links to, and sets up the
// single onboarding SNS topic in AWS_REGION. The bucket's policy must make the template object publicly readable.
type AwsPublishTemplate struct{}

func (*AwsPublishTemplate) Name() string { return "aws:publish-template" }
func (*AwsPublishTemplate) Description() string {
	return "Publish the CloudFormation template for one-click AWS connections, and the onboarding callback topic"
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

	endpoint, err := urls.Route(ctx, "webhooks.aws.onboarding")
	if err != nil {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	topicARN, err := openCallbacks(ctx, driver, aws.Workload(setup.Region), setup.Topic, endpoint)
	if err != nil {
		return err
	}
	c.Line("Stacks report to " + topicARN + " → " + endpoint)

	return nil
}

func openCallbacks(ctx context.Context, driver aws.Driver, target aws.Target, topic, endpoint string) (string, error) {
	topicARN, err := driver.CreateTopic(ctx, target, topic)
	if err != nil {
		return "", err
	}
	if err := driver.OpenTopic(ctx, target, topicARN); err != nil {
		return "", err
	}
	_, err = driver.SubscribeHTTPS(ctx, target, topicARN, endpoint)

	return topicARN, err
}
