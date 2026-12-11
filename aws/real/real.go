// Package real talks to AWS: each call runs with the target's connection credentials, or the server's own for
// workload targets.
package real

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	sestypes "github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"uuid"

	"app/aws"
)

type AWS struct {
	workload    awssdk.Config
	throttle    func(ctx context.Context, target aws.Target) error
	credentials func(ctx context.Context, connection uuid.UUID) (aws.Credentials, error)

	mu        sync.Mutex
	providers map[connectionKey]awssdk.CredentialsProvider
	identity  *aws.CallerIdentity
	checked   bool
}

type connectionKey struct {
	id      uuid.UUID
	version int32
}

// New loads the server's own credentials, from the named profile in ~/.aws when profile isn't empty. throttle
// guards SES control-plane calls; credentials looks up how a connection signs in.
func New(
	ctx context.Context,
	profile string,
	throttle func(ctx context.Context, target aws.Target) error,
	connectionCredentials func(ctx context.Context, connection uuid.UUID) (aws.Credentials, error),
) (*AWS, error) {
	var options []func(*config.LoadOptions) error
	if profile != "" {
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
	key := connectionKey{target.Connection, signIn.Version}
	a.mu.Lock()
	defer a.mu.Unlock()
	if provider, ok := a.providers[key]; ok {
		return provider, nil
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

func (a *AWS) sqs(ctx context.Context, target aws.Target) (*sqs.Client, error) {
	cfg, err := a.config(ctx, target)

	return sqs.NewFromConfig(cfg), err
}

// failure names the action to add for a missing permission; anything else keeps AWS's own explanation.
func failure(action string, err error) error {
	if hasCode(err, "AccessDenied", "AccessDeniedException", "AuthorizationError", "AuthorizationErrorException") {
		return &aws.AccessDenied{Action: action}
	}

	return fmt.Errorf("%s: %w", action, err)
}

func hasCode(err error, codes ...string) bool {
	var apiErr smithy.APIError

	return errors.As(err, &apiErr) && slices.Contains(codes, apiErr.ErrorCode())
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
	defer a.mu.Unlock()
	if a.checked {
		return a.identity, nil
	}
	if a.workload.Credentials == nil {
		a.checked = true
		return nil, nil
	}
	if _, err := a.workload.Credentials.Retrieve(ctx); err != nil {
		a.checked = true
		return nil, nil
	}
	caller, err := sts.NewFromConfig(a.workload, func(options *sts.Options) {
		options.Region = cmp.Or(options.Region, "us-east-1")
	}).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return nil, failure("sts:GetCallerIdentity", err)
	}
	a.identity = &aws.CallerIdentity{AccountID: awssdk.ToString(caller.Account), ARN: awssdk.ToString(caller.Arn)}
	a.checked = true

	return a.identity, nil
}

func (a *AWS) Account(ctx context.Context, target aws.Target) (aws.SesAccount, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return aws.SesAccount{}, err
	}
	account, err := client.GetAccount(ctx, &sesv2.GetAccountInput{})
	if err != nil {
		return aws.SesAccount{}, failure("ses:GetAccount", err)
	}

	result := aws.SesAccount{
		ProductionAccess:  account.ProductionAccessEnabled,
		SendingEnabled:    account.SendingEnabled,
		EnforcementStatus: awssdk.ToString(account.EnforcementStatus),
	}
	if quota := account.SendQuota; quota != nil {
		result.Max24h, result.MaxRate, result.Sent24h = quota.Max24HourSend, quota.MaxSendRate, quota.SentLast24Hours
	}
	if account.Details != nil && account.Details.ReviewDetails != nil {
		review := account.Details.ReviewDetails
		status := aws.ReviewFailed
		switch review.Status {
		case sestypes.ReviewStatusPending:
			status = aws.ReviewPending
		case sestypes.ReviewStatusGranted:
			status = aws.ReviewGranted
		case sestypes.ReviewStatusDenied:
			status = aws.ReviewDenied
		}
		result.Review = &aws.AccountReview{CaseID: awssdk.ToString(review.CaseId), Status: status}
	}

	return result, nil
}

func (a *AWS) RequestProductionAccess(ctx context.Context, target aws.Target, request aws.ProductionAccessRequest) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	mailType := sestypes.MailTypeTransactional
	if request.MailType == aws.Marketing {
		mailType = sestypes.MailTypeMarketing
	}
	_, err = client.PutAccountDetails(ctx, &sesv2.PutAccountDetailsInput{
		MailType:                        mailType,
		WebsiteURL:                      &request.WebsiteURL,
		UseCaseDescription:              &request.UseCase,
		AdditionalContactEmailAddresses: request.Contacts,
		ContactLanguage:                 sestypes.ContactLanguageEn,
		ProductionAccessEnabled:         awssdk.Bool(true),
	})
	if err != nil && !hasCode(err, "ConflictException") {
		return failure("ses:PutAccountDetails", err)
	}

	return nil
}

func (a *AWS) EnableAccountSuppression(ctx context.Context, target aws.Target) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	// An account that already chose its suppression reasons keeps them.
	account, err := client.GetAccount(ctx, &sesv2.GetAccountInput{})
	if err != nil {
		return failure("ses:GetAccount", err)
	}
	if account.SuppressionAttributes != nil && len(account.SuppressionAttributes.SuppressedReasons) > 0 {
		return nil
	}
	_, err = client.PutAccountSuppressionAttributes(ctx, &sesv2.PutAccountSuppressionAttributesInput{
		SuppressedReasons: []sestypes.SuppressionListReason{
			sestypes.SuppressionListReasonBounce,
			sestypes.SuppressionListReasonComplaint,
		},
	})
	if err != nil {
		return failure("ses:PutAccountSuppressionAttributes", err)
	}

	return nil
}

func (a *AWS) CreateConfigurationSet(ctx context.Context, target aws.Target, name string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.CreateConfigurationSet(ctx, &sesv2.CreateConfigurationSetInput{ConfigurationSetName: &name})
	if err != nil && !hasCode(err, "AlreadyExistsException") {
		return failure("ses:CreateConfigurationSet", err)
	}

	return nil
}

func (a *AWS) PutEventDestination(ctx context.Context, target aws.Target, configurationSet string, destination aws.EventDestination) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	existing, err := client.GetConfigurationSetEventDestinations(ctx, &sesv2.GetConfigurationSetEventDestinationsInput{
		ConfigurationSetName: &configurationSet,
	})
	if err != nil {
		return failure("ses:GetConfigurationSetEventDestinations", err)
	}

	eventTypes := make([]sestypes.EventType, len(destination.EventTypes))
	for i, eventType := range destination.EventTypes {
		eventTypes[i] = sestypes.EventType(eventType)
	}
	index := slices.IndexFunc(existing.EventDestinations, func(current sestypes.EventDestination) bool {
		return awssdk.ToString(current.Name) == destination.Name
	})
	if index >= 0 && same(existing.EventDestinations[index], destination) {
		return nil
	}

	definition := &sestypes.EventDestinationDefinition{
		Enabled:            true,
		MatchingEventTypes: eventTypes,
		SnsDestination:     &sestypes.SnsDestination{TopicArn: &destination.TopicARN},
	}
	if index >= 0 {
		_, err = client.UpdateConfigurationSetEventDestination(ctx, &sesv2.UpdateConfigurationSetEventDestinationInput{
			ConfigurationSetName: &configurationSet,
			EventDestinationName: &destination.Name,
			EventDestination:     definition,
		})
		if err != nil {
			return failure("ses:UpdateConfigurationSetEventDestination", err)
		}
		return nil
	}
	_, err = client.CreateConfigurationSetEventDestination(ctx, &sesv2.CreateConfigurationSetEventDestinationInput{
		ConfigurationSetName: &configurationSet,
		EventDestinationName: &destination.Name,
		EventDestination:     definition,
	})
	if err != nil {
		return failure("ses:CreateConfigurationSetEventDestination", err)
	}

	return nil
}

func same(current sestypes.EventDestination, wanted aws.EventDestination) bool {
	if !current.Enabled || current.SnsDestination == nil || awssdk.ToString(current.SnsDestination.TopicArn) != wanted.TopicARN {
		return false
	}
	types := make([]string, len(current.MatchingEventTypes))
	for i, eventType := range current.MatchingEventTypes {
		types[i] = string(eventType)
	}
	slices.Sort(types)

	return slices.Equal(types, slices.Sorted(slices.Values(wanted.EventTypes)))
}

func (a *AWS) CreateEmailIdentity(ctx context.Context, target aws.Target, name, configurationSet string) (aws.EmailIdentity, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return aws.EmailIdentity{}, err
	}
	input := &sesv2.CreateEmailIdentityInput{EmailIdentity: &name}
	if configurationSet != "" {
		input.ConfigurationSetName = &configurationSet
	}
	if _, err := client.CreateEmailIdentity(ctx, input); err != nil && !hasCode(err, "AlreadyExistsException") {
		return aws.EmailIdentity{}, failure("ses:CreateEmailIdentity", err)
	}

	identity, err := a.EmailIdentity(ctx, target, name)
	if err != nil {
		return aws.EmailIdentity{}, err
	}
	if identity == nil {
		return aws.EmailIdentity{}, fmt.Errorf("SES created %s but can't find it", name)
	}

	return *identity, nil
}

func (a *AWS) EmailIdentity(ctx context.Context, target aws.Target, name string) (*aws.EmailIdentity, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return nil, err
	}
	found, err := client.GetEmailIdentity(ctx, &sesv2.GetEmailIdentityInput{EmailIdentity: &name})
	if hasCode(err, "NotFoundException") {
		return nil, nil
	}
	if err != nil {
		return nil, failure("ses:GetEmailIdentity", err)
	}

	identity := &aws.EmailIdentity{
		Name:             name,
		Verified:         found.VerifiedForSendingStatus,
		DkimStatus:       aws.DkimNotStarted,
		DkimZone:         dkimZone(target.Region),
		ConfigurationSet: awssdk.ToString(found.ConfigurationSetName),
	}
	if dkim := found.DkimAttributes; dkim != nil {
		identity.DkimStatus = dkimStatus(dkim.Status)
		identity.DkimTokens = dkim.Tokens
	}
	if from := found.MailFromAttributes; from != nil {
		identity.MailFromDomain = awssdk.ToString(from.MailFromDomain)
		identity.MailFromStatus = aws.MailFromPending
		switch from.MailFromDomainStatus {
		case sestypes.MailFromDomainStatusSuccess:
			identity.MailFromStatus = aws.MailFromSuccess
		case sestypes.MailFromDomainStatusFailed:
			identity.MailFromStatus = aws.MailFromFailed
		case sestypes.MailFromDomainStatusTemporaryFailure:
			identity.MailFromStatus = aws.MailFromTemporaryFailure
		}
	}

	return identity, nil
}

func (a *AWS) EmailIdentities(ctx context.Context, target aws.Target) ([]aws.ListedIdentity, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return nil, err
	}
	listed := []aws.ListedIdentity{}
	pages := sesv2.NewListEmailIdentitiesPaginator(client, &sesv2.ListEmailIdentitiesInput{PageSize: awssdk.Int32(1000)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, failure("ses:ListEmailIdentities", err)
		}
		for _, identity := range page.EmailIdentities {
			listed = append(listed, aws.ListedIdentity{
				Name:     strings.ToLower(awssdk.ToString(identity.IdentityName)),
				Verified: identity.VerificationStatus == sestypes.VerificationStatusSuccess,
			})
		}
	}
	slices.SortFunc(listed, func(a, b aws.ListedIdentity) int { return strings.Compare(a.Name, b.Name) })

	return listed, nil
}

func dkimStatus(status sestypes.DkimStatus) aws.DkimStatus {
	switch status {
	case sestypes.DkimStatusSuccess:
		return aws.DkimSuccess
	case sestypes.DkimStatusFailed:
		return aws.DkimFailed
	case sestypes.DkimStatusTemporaryFailure:
		return aws.DkimTemporaryFailure
	case sestypes.DkimStatusNotStarted:
		return aws.DkimNotStarted
	}

	return aws.DkimPending
}

// dkimZone is where DKIM CNAMEs point: regions launched after 2019 sign under their own zone.
func dkimZone(region string) string {
	ownZone := []string{"af-south-1", "ap-northeast-3", "ap-southeast-3", "eu-south-1", "il-central-1", "me-south-1"}
	if slices.Contains(ownZone, region) {
		return "dkim." + region + ".amazonses.com"
	}

	return "dkim.amazonses.com"
}

func (a *AWS) PutMailFrom(ctx context.Context, target aws.Target, identity, mailFromDomain string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.PutEmailIdentityMailFromAttributes(ctx, &sesv2.PutEmailIdentityMailFromAttributesInput{
		EmailIdentity:       &identity,
		MailFromDomain:      &mailFromDomain,
		BehaviorOnMxFailure: sestypes.BehaviorOnMxFailureUseDefaultValue,
	})
	if err != nil {
		return failure("ses:PutEmailIdentityMailFromAttributes", err)
	}

	return nil
}

func (a *AWS) PutIdentityConfigurationSet(ctx context.Context, target aws.Target, identity, configurationSet string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.PutEmailIdentityConfigurationSetAttributes(ctx, &sesv2.PutEmailIdentityConfigurationSetAttributesInput{
		EmailIdentity:        &identity,
		ConfigurationSetName: &configurationSet,
	})
	if err != nil {
		return failure("ses:PutEmailIdentityConfigurationSetAttributes", err)
	}

	return nil
}

func (a *AWS) DeleteEmailIdentity(ctx context.Context, target aws.Target, identity string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	_, err = client.DeleteEmailIdentity(ctx, &sesv2.DeleteEmailIdentityInput{EmailIdentity: &identity})
	if err != nil && !hasCode(err, "NotFoundException") {
		return failure("ses:DeleteEmailIdentity", err)
	}

	return nil
}

func (a *AWS) AccountSuppressions(ctx context.Context, target aws.Target) ([]aws.AccountSuppression, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return nil, err
	}
	var suppressions []aws.AccountSuppression
	pages := sesv2.NewListSuppressedDestinationsPaginator(client, &sesv2.ListSuppressedDestinationsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, failure("ses:ListSuppressedDestinations", err)
		}
		for _, summary := range page.SuppressedDestinationSummaries {
			suppressions = append(suppressions, aws.AccountSuppression{
				Email:  awssdk.ToString(summary.EmailAddress),
				Reason: string(summary.Reason),
			})
		}
	}

	return suppressions, nil
}

func (a *AWS) SendEmail(ctx context.Context, target aws.Target, email aws.OutgoingEmail) (aws.SendOutcome, error) {
	cfg, err := a.config(ctx, target)
	if err != nil {
		return aws.SendOutcome{}, fmt.Errorf("load credentials for %s: %w", target.Region, err)
	}

	content := func(text string) *sestypes.Content {
		return &sestypes.Content{Data: &text, Charset: awssdk.String("UTF-8")}
	}
	message := &sestypes.Message{Subject: content(email.Subject), Body: &sestypes.Body{}}
	if email.HTML != nil {
		message.Body.Html = content(*email.HTML)
	}
	if email.Text != nil {
		message.Body.Text = content(*email.Text)
	}
	for _, header := range email.Headers {
		message.Headers = append(message.Headers, sestypes.MessageHeader{Name: &header[0], Value: &header[1]})
	}
	tags := make([]sestypes.MessageTag, len(email.Tags))
	for i, tag := range email.Tags {
		tags[i] = sestypes.MessageTag{Name: &tag[0], Value: &tag[1]}
	}

	// A retried send can deliver the same email twice, so the client never retries.
	sent, err := sesv2.NewFromConfig(cfg, func(options *sesv2.Options) {
		options.Retryer = awssdk.NopRetryer{}
	}).SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress:     &email.From,
		Destination:          &sestypes.Destination{ToAddresses: email.To, CcAddresses: email.Cc, BccAddresses: email.Bcc},
		ReplyToAddresses:     email.ReplyTo,
		Content:              &sestypes.EmailContent{Simple: message},
		ConfigurationSetName: &email.ConfigurationSet,
		EmailTags:            tags,
	})
	if neverReached(err) {
		return aws.SendOutcome{}, fmt.Errorf("reach SES in %s: %w", target.Region, err)
	} else if err != nil {
		return outcome(err), nil
	}
	if sent.MessageId == nil {
		return aws.SendOutcome{Kind: aws.AcceptedWithoutID}, nil
	}

	return aws.SendOutcome{Kind: aws.Accepted, MessageID: *sent.MessageId}, nil
}

// neverReached is a failure to connect to SES at all, such as a DNS lookup or a refused connection, so the email
// certainly wasn't sent.
func neverReached(err error) bool {
	var dnsErr *net.DNSError
	var opErr *net.OpError

	return errors.As(err, &dnsErr) || errors.As(err, &opErr) && opErr.Op == "dial"
}

func outcome(err error) aws.SendOutcome {
	var apiErr smithy.APIError
	var response *smithyhttp.ResponseError
	switch {
	case accountBlocked(err):
		errors.As(err, &apiErr)
		return aws.SendOutcome{Kind: aws.Blocked, Code: apiErr.ErrorCode(), Message: apiErr.ErrorMessage()}
	case hasCode(err, "TooManyRequestsException", "Throttling", "ThrottlingException"):
		return aws.SendOutcome{Kind: aws.Throttled}
	case errors.As(err, &response) && response.HTTPStatusCode() >= 500:
		return aws.SendOutcome{Kind: aws.ServerError, Message: err.Error()}
	case errors.As(err, &apiErr):
		return aws.SendOutcome{Kind: aws.Rejected, Code: apiErr.ErrorCode(), Message: apiErr.ErrorMessage()}
	}

	// No answer from SES: the request may have reached it, so whether it sent is unknown.
	return aws.SendOutcome{Kind: aws.TimedOut, Message: err.Error()}
}

// accountBlocked is SES refusing all of the account's sends in the region: AWS paused or suspended sending, or the
// daily quota is used up. SES names the quota only in the message, under whichever throttling or limit code.
func accountBlocked(err error) bool {
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		return false
	}

	return hasCode(err, "SendingPausedException", "AccountSuspendedException") ||
		strings.Contains(strings.ToLower(apiErr.ErrorMessage()), "daily message quota exceeded")
}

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
		if _, err := client.DeleteMessageBatch(ctx, &sqs.DeleteMessageBatchInput{QueueUrl: &queueURL, Entries: entries}); err != nil {
			return failure("sqs:DeleteMessageBatch", err)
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
