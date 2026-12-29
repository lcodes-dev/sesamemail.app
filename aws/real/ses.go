package real

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	sestypes "github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"app/aws"
)

func (a *AWS) Account(ctx context.Context, target aws.Target) (aws.SesAccount, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return aws.SesAccount{}, err
	}
	account, err := client.GetAccount(ctx, &sesv2.GetAccountInput{})
	if err != nil {
		if hasCode(err, "RegionDisabledException", "OptInRequired", "UnrecognizedClientException", "InvalidClientTokenId") {
			return aws.SesAccount{}, fmt.Errorf("ses:GetAccount: %w", aws.ErrRegionDisabled)
		}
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
	if account.PricingAttributes != nil && account.PricingAttributes.CurrentPlan != sestypes.PricingPlanNone {
		result.Plan = string(account.PricingAttributes.CurrentPlan)
	}
	if account.DeliveryAttributes != nil {
		result.EveryRegion = account.DeliveryAttributes.SharedPoolDeliveryMode == sestypes.AccountSharedPoolDeliveryModeGlobal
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
	switch {
	case err == nil:
		return nil
	case !hasCode(err, "ConflictException"):
		return failure("ses:PutAccountDetails", err)
	}
	account, err := a.Account(ctx, target)
	if err != nil {
		return err
	}
	if account.Review != nil && account.Review.Status != aws.ReviewPending {
		return aws.ErrReviewClosed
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

func (a *AWS) DnsSetup(ctx context.Context, target aws.Target, identity string) (aws.DnsSetup, error) {
	client, err := a.ses(ctx, target)
	if err != nil {
		return aws.DnsSetup{}, err
	}
	out, err := client.CreateDnsSetupUrl(ctx, &sesv2.CreateDnsSetupUrlInput{
		EmailIdentity: &identity,
		Dkim:          &sestypes.DnsSetupDkim{},
		MailFrom:      &sestypes.DnsSetupMailFrom{},
		Dmarc:         &sestypes.DnsSetupDmarc{},
	})
	if hasCode(err, "DnsSetupNotSupportedException") {
		return aws.DnsSetup{}, aws.ErrDnsSetupUnsupported
	}
	if err != nil {
		return aws.DnsSetup{}, failure("ses:CreateDnsSetupUrl", err)
	}

	return aws.DnsSetup{Provider: awssdk.ToString(out.DnsProvider), URL: awssdk.ToString(out.SetupUrl)}, nil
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
	for _, file := range email.Attachments {
		message.Attachments = append(message.Attachments, sestypes.Attachment{
			FileName: &file.Filename, ContentType: &file.ContentType, RawContent: file.Body,
			ContentDisposition:      sestypes.AttachmentContentDispositionAttachment,
			ContentTransferEncoding: sestypes.AttachmentContentTransferEncodingBase64,
		})
	}
	tags := make([]sestypes.MessageTag, len(email.Tags))
	for i, tag := range email.Tags {
		tags[i] = sestypes.MessageTag{Name: &tag[0], Value: &tag[1]}
	}

	input := &sesv2.SendEmailInput{
		FromEmailAddress: &email.From,
		Destination:      &sestypes.Destination{ToAddresses: email.To, CcAddresses: email.Cc, BccAddresses: email.Bcc},
		ReplyToAddresses: email.ReplyTo,
		Content:          &sestypes.EmailContent{Simple: message},
		EmailTags:        tags,
	}
	if email.ConfigurationSet != "" {
		input.ConfigurationSetName = &email.ConfigurationSet
	}

	// A retried send can deliver the same email twice, so the client never retries.
	sent, err := sesv2.NewFromConfig(cfg, func(options *sesv2.Options) {
		options.Retryer = awssdk.NopRetryer{}
	}).SendEmail(ctx, input)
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
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return true
	}
	opErr, ok := errors.AsType[*net.OpError](err)

	return ok && opErr.Op == "dial"
}

func outcome(err error) aws.SendOutcome {
	apiErr, hasAPI := errors.AsType[smithy.APIError](err)
	response, hasResponse := errors.AsType[*smithyhttp.ResponseError](err)
	switch {
	case hasAPI && accountBlocked(apiErr):
		return aws.SendOutcome{Kind: aws.Blocked, Code: apiErr.ErrorCode(), Message: apiErr.ErrorMessage()}
	case hasAPI && (apiErr.ErrorCode() == "TooManyRequestsException" || apiErr.ErrorCode() == "Throttling" || apiErr.ErrorCode() == "ThrottlingException"):
		return aws.SendOutcome{Kind: aws.Throttled}
	case hasResponse && response.HTTPStatusCode() >= 500:
		return aws.SendOutcome{Kind: aws.ServerError, Message: err.Error()}
	case hasAPI:
		return aws.SendOutcome{Kind: aws.Rejected, Code: apiErr.ErrorCode(), Message: apiErr.ErrorMessage()}
	}

	// No answer from SES: the request may have reached it, so whether it sent is unknown.
	return aws.SendOutcome{Kind: aws.TimedOut, Message: err.Error()}
}

// accountBlocked is SES refusing all of the account's sends in the region: AWS paused or suspended sending, or the
// daily quota is used up. SES names the quota only in the message, under whichever throttling or limit code.
func accountBlocked(apiErr smithy.APIError) bool {
	code := apiErr.ErrorCode()

	return code == "SendingPausedException" || code == "AccountSuspendedException" ||
		strings.Contains(strings.ToLower(apiErr.ErrorMessage()), "daily message quota exceeded")
}
