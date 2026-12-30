package real

import (
	"context"
	"fmt"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"

	"app/aws"
	sesameiam "app/aws/iam"
)

func (a *AWS) iam(ctx context.Context, target aws.Target) (*iam.Client, error) {
	cfg, err := a.config(ctx, target)

	return iam.NewFromConfig(cfg), err
}

func (a *AWS) CreateSendCredentials(ctx context.Context, target aws.Target, userName string) (aws.SendCredentials, error) {
	client, err := a.iam(ctx, target)
	if err != nil {
		return aws.SendCredentials{}, err
	}

	policyARN, err := a.sendPolicyARN(ctx, client)
	if err != nil {
		return aws.SendCredentials{}, err
	}
	if policyARN == nil {
		return aws.SendCredentials{}, aws.ErrSendPolicyMissing
	}

	if _, err := client.CreateUser(ctx, &iam.CreateUserInput{
		UserName: &userName,
		Path:     awssdk.String(sesameiam.SendPath),
	}); err != nil {
		return aws.SendCredentials{}, failure("iam:CreateUser", err)
	}

	if _, err := client.AttachUserPolicy(ctx, &iam.AttachUserPolicyInput{
		UserName:  &userName,
		PolicyArn: policyARN,
	}); err != nil {
		_, _ = client.DeleteUser(ctx, &iam.DeleteUserInput{UserName: &userName})
		return aws.SendCredentials{}, failure("iam:AttachUserPolicy", err)
	}

	key, err := client.CreateAccessKey(ctx, &iam.CreateAccessKeyInput{UserName: &userName})
	if err == nil && key.AccessKey == nil {
		err = fmt.Errorf("AWS returned no access key for %s", userName)
	}
	if err != nil {
		_, _ = client.DetachUserPolicy(ctx, &iam.DetachUserPolicyInput{UserName: &userName, PolicyArn: policyARN})
		_, _ = client.DeleteUser(ctx, &iam.DeleteUserInput{UserName: &userName})
		return aws.SendCredentials{}, failure("iam:CreateAccessKey", err)
	}

	return aws.SendCredentials{
		UserName:        userName,
		AccessKeyID:     awssdk.ToString(key.AccessKey.AccessKeyId),
		SecretAccessKey: awssdk.ToString(key.AccessKey.SecretAccessKey),
	}, nil
}

func (a *AWS) sendPolicyARN(ctx context.Context, client *iam.Client) (*string, error) {
	pages := iam.NewListPoliciesPaginator(client, &iam.ListPoliciesInput{
		Scope:      iamtypes.PolicyScopeTypeLocal,
		PathPrefix: awssdk.String(sesameiam.SendPath),
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, failure("iam:ListPolicies", err)
		}
		for _, policy := range page.Policies {
			if policy.Arn != nil {
				return policy.Arn, nil
			}
		}
	}

	return nil, nil
}

func (a *AWS) DeleteSendCredentials(ctx context.Context, target aws.Target, userName string) error {
	client, err := a.iam(ctx, target)
	if err != nil {
		return err
	}

	keyPages := iam.NewListAccessKeysPaginator(client, &iam.ListAccessKeysInput{UserName: &userName})
	for keyPages.HasMorePages() {
		page, err := keyPages.NextPage(ctx)
		if noSuchEntity(err) {
			return nil
		}
		if err != nil {
			return failure("iam:ListAccessKeys", err)
		}
		for _, key := range page.AccessKeyMetadata {
			_, err := client.DeleteAccessKey(ctx, &iam.DeleteAccessKeyInput{
				UserName:    &userName,
				AccessKeyId: key.AccessKeyId,
			})
			if err != nil && !noSuchEntity(err) {
				return failure("iam:DeleteAccessKey", err)
			}
		}
	}

	policyPages := iam.NewListAttachedUserPoliciesPaginator(client, &iam.ListAttachedUserPoliciesInput{UserName: &userName})
	for policyPages.HasMorePages() {
		page, err := policyPages.NextPage(ctx)
		if noSuchEntity(err) {
			return nil
		}
		if err != nil {
			return failure("iam:ListAttachedUserPolicies", err)
		}
		for _, policy := range page.AttachedPolicies {
			_, err := client.DetachUserPolicy(ctx, &iam.DetachUserPolicyInput{
				UserName:  &userName,
				PolicyArn: policy.PolicyArn,
			})
			if err != nil && !noSuchEntity(err) {
				return failure("iam:DetachUserPolicy", err)
			}
		}
	}

	_, err = client.DeleteUser(ctx, &iam.DeleteUserInput{UserName: &userName})
	if err != nil && !noSuchEntity(err) {
		return failure("iam:DeleteUser", err)
	}

	return nil
}

func noSuchEntity(err error) bool {
	return hasCode(err, "NoSuchEntity", "NoSuchEntityException")
}
