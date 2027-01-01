package real

import (
	"context"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	sestypes "github.com/aws/aws-sdk-go-v2/service/sesv2/types"

	"app/aws"
)

func (a *AWS) Suppress(ctx context.Context, target aws.Target, email, reason string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	sesReason := sestypes.SuppressionListReasonBounce
	if strings.EqualFold(reason, "complaint") {
		sesReason = sestypes.SuppressionListReasonComplaint
	}
	_, err = client.PutSuppressedDestination(ctx, &sesv2.PutSuppressedDestinationInput{EmailAddress: &email, Reason: sesReason})
	if err != nil {
		return failure("ses:PutSuppressedDestination", err)
	}

	return nil
}

func (a *AWS) Unsuppress(ctx context.Context, target aws.Target, email string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.DeleteSuppressedDestination(ctx, &sesv2.DeleteSuppressedDestinationInput{EmailAddress: &email})
	if err != nil && !hasCode(err, "NotFoundException") {
		return failure("ses:DeleteSuppressedDestination", err)
	}

	return nil
}

func (a *AWS) CreateDedicatedPool(ctx context.Context, target aws.Target, name string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.CreateDedicatedIpPool(ctx, &sesv2.CreateDedicatedIpPoolInput{PoolName: &name, ScalingMode: sestypes.ScalingModeManaged})
	if err != nil && !hasCode(err, "AlreadyExistsException") {
		return failure("ses:CreateDedicatedIpPool", err)
	}

	return nil
}

func (a *AWS) DeleteDedicatedPool(ctx context.Context, target aws.Target, name string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.DeleteDedicatedIpPool(ctx, &sesv2.DeleteDedicatedIpPoolInput{PoolName: &name})
	if err != nil && !hasCode(err, "NotFoundException") {
		return failure("ses:DeleteDedicatedIpPool", err)
	}

	return nil
}

func (a *AWS) DedicatedIPs(ctx context.Context, target aws.Target, pool string) ([]string, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return nil, err
	}
	ips := []string{}
	pages := sesv2.NewGetDedicatedIpsPaginator(client, &sesv2.GetDedicatedIpsInput{PoolName: &pool})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, failure("ses:GetDedicatedIps", err)
		}
		for _, ip := range page.DedicatedIps {
			ips = append(ips, awssdk.ToString(ip.Ip))
		}
	}

	return ips, nil
}

func (a *AWS) PutDelivery(ctx context.Context, target aws.Target, configurationSet string, delivery aws.Delivery) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	input := &sesv2.PutConfigurationSetDeliveryOptionsInput{
		ConfigurationSetName: &configurationSet, SharedPoolDeliveryMode: sestypes.SharedPoolDeliveryModeAccount,
	}
	if delivery.Pool != "" {
		input.SendingPoolName = &delivery.Pool
	}
	if delivery.EveryRegion {
		input.SharedPoolDeliveryMode = sestypes.SharedPoolDeliveryModeGlobal
	}
	if _, err = client.PutConfigurationSetDeliveryOptions(ctx, input); err != nil {
		return failure("ses:PutConfigurationSetDeliveryOptions", err)
	}

	return nil
}

func (a *AWS) PutValidation(ctx context.Context, target aws.Target, configurationSet string, on bool) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	threshold := &sestypes.SuppressionConditionThreshold{ConditionThresholdEnabled: sestypes.FeatureStatusDisabled}
	if on {
		threshold.ConditionThresholdEnabled = sestypes.FeatureStatusEnabled
		threshold.OverallConfidenceThreshold = &sestypes.SuppressionConfidenceThreshold{
			ConfidenceVerdictThreshold: sestypes.SuppressionConfidenceVerdictThresholdManaged,
		}
	}
	_, err = client.PutConfigurationSetSuppressionOptions(ctx, &sesv2.PutConfigurationSetSuppressionOptionsInput{
		ConfigurationSetName: &configurationSet,
		SuppressedReasons:    []sestypes.SuppressionListReason{sestypes.SuppressionListReasonBounce, sestypes.SuppressionListReasonComplaint},
		ValidationOptions:    &sestypes.SuppressionValidationOptions{ConditionThreshold: threshold},
	})
	if err != nil {
		return failure("ses:PutConfigurationSetSuppressionOptions", err)
	}

	return nil
}
