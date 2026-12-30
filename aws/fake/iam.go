package fake

import (
	"context"
	"strings"

	"app/aws"
)

// WithoutSendPolicy stands in for an account whose CloudFormation stack doesn't create the send-only managed policy.
func (f *AWS) WithoutSendPolicy() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.withoutSendPolicy = true
}

// SendUser returns the IAM user created for direct sending, if it exists.
func (f *AWS) SendUser(userName string) (aws.SendCredentials, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	credentials, ok := f.sendUsers[userName]

	return credentials, ok
}

func (f *AWS) CreateSendCredentials(ctx context.Context, target aws.Target, userName string) (aws.SendCredentials, error) {
	if err := f.call(ctx, "iam:ListPolicies", target); err != nil {
		return aws.SendCredentials{}, err
	}
	f.mu.Lock()
	withoutPolicy := f.withoutSendPolicy
	f.mu.Unlock()
	if withoutPolicy {
		return aws.SendCredentials{}, aws.ErrSendPolicyMissing
	}

	if err := f.call(ctx, "iam:CreateUser", target); err != nil {
		return aws.SendCredentials{}, err
	}
	if err := f.call(ctx, "iam:AttachUserPolicy", target); err != nil {
		return aws.SendCredentials{}, err
	}
	if err := f.call(ctx, "iam:CreateAccessKey", target); err != nil {
		return aws.SendCredentials{}, err
	}

	credentials := aws.SendCredentials{
		UserName:        userName,
		AccessKeyID:     "AKIA" + strings.ToUpper(hashed(userName+":id", 8)),
		SecretAccessKey: hashed(userName+":secret", 20),
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sendUsers[userName] = credentials

	return credentials, nil
}

func (f *AWS) DeleteSendCredentials(ctx context.Context, target aws.Target, userName string) error {
	if err := f.call(ctx, "iam:ListAccessKeys", target); err != nil {
		return err
	}
	f.mu.Lock()
	_, ok := f.sendUsers[userName]
	f.mu.Unlock()
	if !ok {
		return nil
	}

	for _, operation := range []string{
		"iam:DeleteAccessKey",
		"iam:ListAttachedUserPolicies",
		"iam:DetachUserPolicy",
		"iam:DeleteUser",
	} {
		if err := f.call(ctx, operation, target); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.sendUsers, userName)

	return nil
}
