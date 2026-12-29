// Package real talks to AWS: each call runs with the target's connection credentials, or the server's own for
// workload targets.
package real

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	"go.laravel.com/httpclient"
	"uuid"

	"app/aws"
	"app/outbound"
)

type AWS struct {
	workload    awssdk.Config
	throttle    func(ctx context.Context, target aws.Target) error
	credentials func(ctx context.Context, connection uuid.UUID) (aws.Credentials, error)
	probe       *httpclient.Client

	mu        sync.Mutex
	providers map[connectionKey]awssdk.CredentialsProvider
	identity  *aws.CallerIdentity
	checked   bool
}

type connectionKey struct {
	id      uuid.UUID
	version int32
	region  string
}

// New loads the server's own credentials: own's keys when set, else the named profile in ~/.aws when profile isn't
// empty, else the SDK's usual chain. throttle guards SES control-plane calls; credentials looks up how a connection
// signs in.
func New(
	ctx context.Context,
	own aws.Credentials,
	profile string,
	throttle func(ctx context.Context, target aws.Target) error,
	connectionCredentials func(ctx context.Context, connection uuid.UUID) (aws.Credentials, error),
) (*AWS, error) {
	var options []func(*config.LoadOptions) error
	switch {
	case own.AccessKeyID != "" && own.SecretAccessKey != "":
		options = append(options, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(own.AccessKeyID, own.SecretAccessKey, ""),
		))
	case profile != "":
		options = append(options, config.WithSharedConfigProfile(profile))
	}
	workload, err := config.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, err
	}

	return &AWS{
		workload:    workload,
		throttle:    throttle,
		credentials: connectionCredentials,
		probe:       outbound.Client(false),
		providers:   map[connectionKey]awssdk.CredentialsProvider{},
	}, nil
}

func (a *AWS) config(ctx context.Context, target aws.Target) (awssdk.Config, error) {
	cfg := a.workload.Copy()
	cfg.Region = target.Region
	if target.Connection == uuid.Nil() {
		return cfg, nil
	}
	provider, err := a.provider(ctx, target)
	if err != nil {
		return cfg, err
	}
	cfg.Credentials = provider

	return cfg, nil
}

func (a *AWS) provider(ctx context.Context, target aws.Target) (awssdk.CredentialsProvider, error) {
	signIn, err := a.credentials(ctx, target.Connection)
	if err != nil {
		return nil, err
	}
	key := connectionKey{target.Connection, signIn.Version, target.Region}
	a.mu.Lock()
	defer a.mu.Unlock()
	if provider, ok := a.providers[key]; ok {
		return provider, nil
	}
	for existing := range a.providers {
		if existing.id == target.Connection && existing.version < signIn.Version {
			delete(a.providers, existing)
		}
	}

	provider := a.workload.Credentials
	switch {
	case signIn.RoleARN != "":
		cfg := a.workload.Copy()
		cfg.Region = target.Region
		provider = awssdk.NewCredentialsCache(stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), signIn.RoleARN,
			func(options *stscreds.AssumeRoleOptions) {
				options.ExternalID = &signIn.ExternalID
				options.RoleSessionName = "sesame"
			}))
	case signIn.AccessKeyID != "":
		provider = credentials.NewStaticCredentialsProvider(signIn.AccessKeyID, signIn.SecretAccessKey, "")
	}
	a.providers[key] = provider

	return provider, nil
}

func (a *AWS) ses(ctx context.Context, target aws.Target) (*sesv2.Client, error) {
	if err := a.throttle(ctx, target); err != nil {
		return nil, err
	}
	cfg, err := a.config(ctx, target)

	return sesv2.NewFromConfig(cfg), err
}

func (a *AWS) sns(ctx context.Context, target aws.Target) (*sns.Client, error) {
	cfg, err := a.config(ctx, target)

	return sns.NewFromConfig(cfg), err
}

// failure names the action to add for a missing permission; anything else keeps AWS's own explanation.
func failure(action string, err error) error {
	if hasCode(err, "AccessDenied", "AccessDeniedException", "AuthorizationError", "AuthorizationErrorException") {
		return &aws.AccessDenied{Action: action}
	}
	if hasCode(err, "RegionDisabledException", "OptInRequired") {
		return fmt.Errorf("%s: %w", action, aws.ErrRegionDisabled)
	}

	return fmt.Errorf("%s: %w", action, err)
}

func hasCode(err error, codes ...string) bool {
	apiErr, ok := errors.AsType[smithy.APIError](err)

	return ok && slices.Contains(codes, apiErr.ErrorCode())
}

func (a *AWS) CallerIdentity(ctx context.Context, target aws.Target) (aws.CallerIdentity, error) {
	cfg, err := a.config(ctx, target)
	if err != nil {
		return aws.CallerIdentity{}, err
	}
	caller, err := sts.NewFromConfig(cfg).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return aws.CallerIdentity{}, failure("sts:GetCallerIdentity", err)
	}

	return aws.CallerIdentity{AccountID: awssdk.ToString(caller.Account), ARN: awssdk.ToString(caller.Arn)}, nil
}

func (a *AWS) WorkloadIdentity(ctx context.Context) (*aws.CallerIdentity, error) {
	a.mu.Lock()
	checked, identity := a.checked, a.identity
	a.mu.Unlock()
	if checked {
		return identity, nil
	}
	if a.workload.Credentials == nil {
		a.mu.Lock()
		a.checked = true
		a.mu.Unlock()
		return nil, nil
	}
	if _, err := a.workload.Credentials.Retrieve(ctx); err != nil {
		a.mu.Lock()
		a.checked = true
		a.mu.Unlock()
		return nil, nil
	}
	caller, err := sts.NewFromConfig(a.workload, func(options *sts.Options) {
		options.Region = cmp.Or(options.Region, "us-east-1")
	}).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return nil, failure("sts:GetCallerIdentity", err)
	}

	found := &aws.CallerIdentity{AccountID: awssdk.ToString(caller.Account), ARN: awssdk.ToString(caller.Arn)}
	a.mu.Lock()
	if !a.checked {
		a.identity = found
		a.checked = true
	}
	identity = a.identity
	a.mu.Unlock()

	return identity, nil
}
