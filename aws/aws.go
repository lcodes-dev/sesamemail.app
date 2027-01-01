// Package aws talks to the AWS services Sesame drives: STS, SES, SNS and S3.
package aws

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"uuid"
)

// Target is one AWS connection in one region.
type Target struct {
	Connection uuid.UUID
	Region     string
}

// Workload is this server's own credentials rather than a customer's connection.
func Workload(region string) Target {
	return Target{Region: region}
}

// Driver is everything Sesame asks of AWS: STS, SES, SNS and S3.
type Driver interface {
	// STS identity
	CallerIdentity(ctx context.Context, target Target) (CallerIdentity, error)
	// WorkloadIdentity is the identity the server itself runs as, or nil when it has none.
	WorkloadIdentity(ctx context.Context) (*CallerIdentity, error)

	// SES sending & configuration
	Account(ctx context.Context, target Target) (SesAccount, error)
	// RequestProductionAccess succeeds when a review is already open: AWS answers a repeat request with a conflict.
	// After AWS closed the account's case it refuses new requests the same way, and this returns ErrReviewClosed.
	RequestProductionAccess(ctx context.Context, target Target, request ProductionAccessRequest) error
	EnableAccountSuppression(ctx context.Context, target Target) error
	// CreateConfigurationSet succeeds when the set already exists: names are deterministic, so an existing set is ours.
	CreateConfigurationSet(ctx context.Context, target Target, name string) error
	PutEventDestination(ctx context.Context, target Target, configurationSet string, destination EventDestination) error
	// CreateEmailIdentity returns the existing identity when the account already has one by that name, as after an
	// earlier try. Identities that were in SES before Sesame are imported instead, and never passed here.
	CreateEmailIdentity(ctx context.Context, target Target, name, configurationSet string) (EmailIdentity, error)
	// EmailIdentity returns nil when the account has no identity by that name.
	EmailIdentity(ctx context.Context, target Target, name string) (*EmailIdentity, error)
	// EmailIdentities lists every identity in the region, whoever made it.
	EmailIdentities(ctx context.Context, target Target) ([]ListedIdentity, error)
	PutMailFrom(ctx context.Context, target Target, identity, mailFromDomain string) error
	// DnsSetup asks SES for a link where the domain's DNS provider publishes its DKIM, MAIL FROM and DMARC records
	// once the owner approves. It returns ErrDnsSetupUnsupported when the provider can't, and no URL when every
	// record is already in place.
	DnsSetup(ctx context.Context, target Target, identity string) (DnsSetup, error)
	PutIdentityConfigurationSet(ctx context.Context, target Target, identity, configurationSet string) error
	// DeleteEmailIdentity succeeds when the identity is already gone.
	DeleteEmailIdentity(ctx context.Context, target Target, identity string) error
	// AccountSuppressions lists the account-level suppression list SES keeps for this region.
	AccountSuppressions(ctx context.Context, target Target) ([]AccountSuppression, error)
	// Suppress adds an address to the account-level suppression list, or updates its reason.
	Suppress(ctx context.Context, target Target, email, reason string) error
	// Unsuppress takes an address off the account-level suppression list, and succeeds when it isn't on it.
	Unsuppress(ctx context.Context, target Target, email string) error
	// CreateDedicatedPool makes a pool of IPs that AWS warms and scales itself. It succeeds when the pool exists.
	CreateDedicatedPool(ctx context.Context, target Target, name string) error
	// DeleteDedicatedPool ends the pool and its charges, and succeeds when it's already gone.
	DeleteDedicatedPool(ctx context.Context, target Target, name string) error
	// DedicatedIPs are the addresses in the pool now. AWS adds and removes them with volume.
	DedicatedIPs(ctx context.Context, target Target, pool string) ([]string, error)
	// PutDelivery sets which IPs the configuration set sends from: the pool, or the shared ones when it's "".
	PutDelivery(ctx context.Context, target Target, configurationSet string, delivery Delivery) error
	// PutValidation turns SES's own address check, which it charges for, on or off for the configuration set.
	PutValidation(ctx context.Context, target Target, configurationSet string, on bool) error
	// RequestCertificate asks for a certificate CloudFront can use for host. The same token gets the same certificate.
	RequestCertificate(ctx context.Context, target Target, host, token string) (string, error)
	Certificate(ctx context.Context, target Target, arn string) (Certificate, error)
	// CreateTrackingDistribution puts host in front of the region's tracking servers over HTTPS. The same token gets
	// the same distribution.
	CreateTrackingDistribution(ctx context.Context, target Target, host, certificateARN, token string) (Distribution, error)
	// AnswersTracking says host reaches the region's tracking servers over HTTPS, from the outside.
	AnswersTracking(ctx context.Context, target Target, host string) (bool, error)
	// PutTracking sends the configuration set's tracked links through host, or Amazon's own domain when it's "".
	PutTracking(ctx context.Context, target Target, configurationSet, host string) error
	// SendEmail must never retry: a retried send can deliver the same email twice... It returns an error only when
	// the email never left Sesame, such as when the credentials couldn't be loaded, so sending again is safe.
	SendEmail(ctx context.Context, target Target, email OutgoingEmail) (SendOutcome, error)
	// CreateSendCredentials makes an IAM user under /sesame-send/ with the send-only managed policy and an access key.
	CreateSendCredentials(ctx context.Context, target Target, userName string) (SendCredentials, error)
	// DeleteSendCredentials removes the user, its keys and attached policies, and succeeds when it's already gone.
	DeleteSendCredentials(ctx context.Context, target Target, userName string) error

	// SNS event pipeline (push via HTTPS webhooks)
	CreateTopic(ctx context.Context, target Target, name string) (string, error)
	// OpenTopic lets any AWS account publish to the topic: customers' stacks report to Sesame's onboarding topic,
	// and their account ids aren't known in advance. Trust comes from the external ID, never from a message.
	OpenTopic(ctx context.Context, target Target, topicARN string) error
	// SubscribeHTTPS subscribes an HTTP(S) webhook endpoint to the topic.
	SubscribeHTTPS(ctx context.Context, target Target, topicARN, endpointURL string) (string, error)
	// Unsubscribe removes an SNS subscription by ARN.
	Unsubscribe(ctx context.Context, target Target, subscriptionARN string) error
	// VerifySNS verifies an incoming SNS webhook message signature.
	VerifySNS(ctx context.Context, message SNSMessage) error
	// ConfirmSubscription confirms an SNS HTTPS subscription via its SubscribeURL.
	ConfirmSubscription(ctx context.Context, subscribeURL string) error
	// UnsubscribeURL unsubscribes an SNS HTTPS endpoint via the UnsubscribeURL carried on a notification.
	UnsubscribeURL(ctx context.Context, unsubscribeURL string) error

	// SES receiving & S3 inbound bucket
	// CreateInboundBucket makes a private bucket SES may write into. It succeeds when the bucket already exists.
	CreateInboundBucket(ctx context.Context, target Target, bucket, accountID string) error
	// KeepInboundMail has the bucket delete each email after days.
	KeepInboundMail(ctx context.Context, target Target, bucket string, days int) error
	// AllowSesPublish lets SES in this account publish to the topic.
	AllowSesPublish(ctx context.Context, target Target, topicARN, accountID string) error
	// ActiveRuleSet is "" when the region has none. Only one can be active: an account that already receives
	// with SES keeps its own.
	ActiveRuleSet(ctx context.Context, target Target) (string, error)
	// ActivateRuleSet creates the rule set and makes it the active one.
	ActivateRuleSet(ctx context.Context, target Target, name string) error
	// ReceiptRules is every rule in the rule set, the account's own included. None when the set doesn't exist.
	ReceiptRules(ctx context.Context, target Target, ruleSet string) ([]ReceiptRule, error)
	// PutReceiptRule creates the rule, or replaces the rule of that name. Other rules stay as they are.
	PutReceiptRule(ctx context.Context, target Target, ruleSet string, rule ReceiptRule) error
	// DeleteReceiptRule succeeds when the rule is already gone.
	DeleteReceiptRule(ctx context.Context, target Target, ruleSet, name string) error
	// InboundObject reads one received email, or returns ErrObjectGone once the bucket has deleted it.
	InboundObject(ctx context.Context, target Target, bucket, key string) ([]byte, error)
	// InboundObjects lists the emails stored under prefix since then, in no particular order.
	InboundObjects(ctx context.Context, target Target, bucket, prefix string, since time.Time) ([]StoredObject, error)
}

// ReceiptRule stores email in Bucket under Prefix and reports it to TopicARN. Read back, Bucket, Prefix and
// TopicARN come from the rule's first S3 action, and are empty for a rule without one.
type ReceiptRule struct {
	Name       string
	Recipients []string
	Bucket     string
	Prefix     string
	TopicARN   string
	Disabled   bool
}

// ErrObjectGone means the bucket no longer has the email.
var ErrObjectGone = errors.New("the bucket no longer has this email")

type StoredObject struct {
	Key      string
	StoredAt time.Time
}

type EventDestination struct {
	Name       string
	TopicARN   string
	EventTypes []string
}

// Certificate is a TLS certificate AWS issues once the CNAME at Host has Value, which AWS names within seconds.
type Certificate struct {
	Host   string
	Value  string
	Issued bool
	Failed bool
}

type Distribution struct {
	ID   string
	Host string
}

// ErrDnsSetupUnsupported means the domain's DNS provider can't publish records on the owner's approval.
var ErrDnsSetupUnsupported = errors.New("the domain's DNS provider doesn't support automatic setup")

// ErrSendPolicyMissing means the CloudFormation stack hasn't created the send-only managed policy in this account.
var ErrSendPolicyMissing = errors.New("the Sesame send-only IAM policy wasn't found in this AWS account")

type SendCredentials struct {
	UserName        string
	AccessKeyID     string
	SecretAccessKey string
}

type DnsSetup struct {
	Provider string
	URL      string
}

// ErrReviewClosed means AWS won't take a new production access request while the account's last case is closed:
// the way back is a reply in that case.
var ErrReviewClosed = errors.New("AWS won't take a new production access request while the account's case is closed")

// ErrRegionDisabled means the target AWS opt-in region is not enabled in the account.
var ErrRegionDisabled = errors.New("this AWS region isn't enabled in the account")

// AccessDenied is a call the connection's IAM policy doesn't allow.
type AccessDenied struct {
	Action string
}

func (e *AccessDenied) Error() string {
	return fmt.Sprintf("access denied — add %s to the IAM policy", e.Action)
}

// ThrottledError means no SES control-plane token became free within the wait.
type ThrottledError struct {
	Key string
}

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("no SES control-plane token for %s became free in time", e.Key)
}

// ThrottledStepTries is the retry budget of a workflow step that calls the SES control plane: each throttled
// try counts against it.
const ThrottledStepTries = 60

type CallerIdentity struct {
	AccountID string `json:"account_id"`
	ARN       string `json:"arn"`
}

// Delivery is where a configuration set's email leaves from.
type Delivery struct {
	Pool string
	// EveryRegion lets SES use well-known shared IPs of other regions when that delivers better.
	EveryRegion bool
}

type SesAccount struct {
	ProductionAccess  bool           `json:"production_access"`
	SendingEnabled    bool           `json:"sending_enabled"`
	EnforcementStatus string         `json:"enforcement_status"`
	Max24h            float64        `json:"max_24h"`
	MaxRate           float64        `json:"max_rate"`
	Sent24h           float64        `json:"sent_24h"`
	Review            *AccountReview `json:"review"`
	// Plan is the account's SES pricing plan, such as PRO, or "" when it pays per email.
	Plan string `json:"plan"`
	// EveryRegion says the account already uses shared IPs of other regions.
	EveryRegion bool `json:"every_region"`
}

type AccountReview struct {
	CaseID string       `json:"case_id"`
	Status ReviewStatus `json:"status"`
}

type ReviewStatus string

// SupportCaseURL is where the account's owner reads and answers AWS's messages about a production access request.
func SupportCaseURL(caseID string) string {
	return "https://support.console.aws.amazon.com/support/home#/case/?displayId=" + url.QueryEscape(caseID)
}

const (
	ReviewPending ReviewStatus = "pending"
	ReviewGranted ReviewStatus = "granted"
	ReviewDenied  ReviewStatus = "denied"
	ReviewFailed  ReviewStatus = "failed"
	// ReviewClosed is a request AWS refused to take because the account's last case is closed.
	ReviewClosed ReviewStatus = "closed"
)

type ProductionAccessRequest struct {
	MailType   MailType `json:"mail_type"`
	WebsiteURL string   `json:"website_url"`
	UseCase    string   `json:"use_case"`
	Contacts   []string `json:"contacts"`
}

type MailType string

const (
	Transactional MailType = "transactional"
	Marketing     MailType = "marketing"
	Both          MailType = "both"
)

type ListedIdentity struct {
	Name     string `json:"name"`
	Verified bool   `json:"verified"`
}

type EmailIdentity struct {
	Name       string
	Verified   bool
	DkimStatus DkimStatus
	DkimTokens []string
	// DkimZone is the zone DKIM CNAMEs point into. It differs between regions, so the driver supplies it.
	DkimZone         string
	ConfigurationSet string
	MailFromDomain   string
	MailFromStatus   MailFromStatus
}

type MailFromStatus string

const (
	MailFromPending          MailFromStatus = "pending"
	MailFromSuccess          MailFromStatus = "success"
	MailFromFailed           MailFromStatus = "failed"
	MailFromTemporaryFailure MailFromStatus = "temporary_failure"
)

type DkimStatus string

const (
	DkimPending          DkimStatus = "pending"
	DkimSuccess          DkimStatus = "success"
	DkimFailed           DkimStatus = "failed"
	DkimTemporaryFailure DkimStatus = "temporary_failure"
	DkimNotStarted       DkimStatus = "not_started"
)

type Attachment struct {
	Filename    string
	ContentType string
	Body        []byte
}

type OutgoingEmail struct {
	From             string
	To               []string
	Cc               []string
	Bcc              []string
	ReplyTo          []string
	Subject          string
	HTML             *string
	Text             *string
	ConfigurationSet string
	Tags             [][2]string
	Headers          [][2]string
	Attachments      []Attachment
}

func (e OutgoingEmail) Recipients() []string {
	return append(append(append([]string{}, e.To...), e.Cc...), e.Bcc...)
}

type SendOutcomeKind string

const (
	Accepted          SendOutcomeKind = "accepted"
	AcceptedWithoutID SendOutcomeKind = "accepted_without_id"
	Throttled         SendOutcomeKind = "throttled"
	Rejected          SendOutcomeKind = "rejected"
	ServerError       SendOutcomeKind = "server_error"
	TimedOut          SendOutcomeKind = "timed_out"
	// Blocked is SES refusing every send of the account in the region for now: the daily quota is used up or AWS
	// paused sending. The email itself is fine and waits for the region to send again.
	Blocked SendOutcomeKind = "blocked"
)

// SendOutcome is how SES answered a send: MessageID is set when it accepted it, Code and Message when it didn't.
type SendOutcome struct {
	Kind      SendOutcomeKind
	MessageID string
	Code      string
	Message   string
}

type AccountSuppression struct {
	Email  string `json:"email"`
	Reason string `json:"reason"`
}

// Credentials are how a connection signs in: a role to assume, access keys, or neither for the server's own.
type Credentials struct {
	// Version changes whenever the credentials do, so a driver knows to sign in again.
	Version         int32
	RoleARN         string
	ExternalID      string
	AccessKeyID     string
	SecretAccessKey string
}
