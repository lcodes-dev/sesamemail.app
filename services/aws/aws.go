// Package aws talks to the AWS services Sesame drives: STS, SES, SNS and SQS.
package aws

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/workflow"
	"uuid"
)

// Target is one AWS connection in one region.
type Target struct {
	Connection uuid.UUID
	Region     string
}

type Identity interface {
	CallerIdentity(ctx context.Context, target Target) (CallerIdentity, error)
	// WorkloadIdentity is the identity the server itself runs as, or nil when it has none.
	WorkloadIdentity(ctx context.Context) (*CallerIdentity, error)
}

type SES interface {
	Account(ctx context.Context, target Target) (SesAccount, error)
	// RequestProductionAccess succeeds when a review is already open: AWS answers a repeat request with a conflict.
	RequestProductionAccess(ctx context.Context, target Target, request ProductionAccessRequest) error
	EnableAccountSuppression(ctx context.Context, target Target) error
	// CreateConfigurationSet succeeds when the set already exists: names are deterministic, so an existing set is ours.
	CreateConfigurationSet(ctx context.Context, target Target, name string) error
	PutEventDestination(ctx context.Context, target Target, configurationSet string, destination EventDestination) error
	// CreateEmailIdentity returns the existing identity when the account already has one by that name: a domain
	// verified by hand, or one created by an earlier try, is adopted rather than refused.
	CreateEmailIdentity(ctx context.Context, target Target, name, configurationSet string) (EmailIdentity, error)
	// EmailIdentity returns nil when the account has no identity by that name.
	EmailIdentity(ctx context.Context, target Target, name string) (*EmailIdentity, error)
	PutMailFrom(ctx context.Context, target Target, identity, mailFromDomain string) error
	PutIdentityConfigurationSet(ctx context.Context, target Target, identity, configurationSet string) error
	// DeleteEmailIdentity succeeds when the identity is already gone.
	DeleteEmailIdentity(ctx context.Context, target Target, identity string) error
	// AccountSuppressions lists the account-level suppression list SES keeps for this region.
	AccountSuppressions(ctx context.Context, target Target) ([]AccountSuppression, error)
	// CreateTenant returns the tenant's ARN, creating it with its own suppression list when it doesn't exist yet.
	CreateTenant(ctx context.Context, target Target, name string) (string, error)
	// AssociateWithTenant succeeds when the resource is already associated.
	AssociateWithTenant(ctx context.Context, target Target, tenant string, resource TenantResource) error
	// DissociateFromTenant succeeds when the resource isn't associated.
	DissociateFromTenant(ctx context.Context, target Target, tenant string, resource TenantResource) error
	PutTenantReputationPolicy(ctx context.Context, target Target, tenantARN, policy string) error
	SetTenantSending(ctx context.Context, target Target, tenantARN string, sending TenantSending) error
	TenantStatus(ctx context.Context, target Target, tenantARN string) (TenantStatus, error)
	// SendEmail must never retry: a retried send can deliver the same email twice...
	SendEmail(ctx context.Context, target Target, email OutgoingEmail) SendOutcome
}

type EventQueue interface {
	CreateTopic(ctx context.Context, target Target, name string) (string, error)
	CreateQueue(ctx context.Context, target Target, queue QueueSpec) (QueueRef, error)
	Subscribe(ctx context.Context, target Target, topicARN, queueARN string) (string, error)
	Receive(ctx context.Context, target Target, queueURL string, max int, wait time.Duration) ([]QueueMessage, error)
	Delete(ctx context.Context, target Target, queueURL string, receiptHandles []string) error
	// Depth is about how many messages wait in the queue.
	Depth(ctx context.Context, target Target, queueURL string) (int64, error)
	// Redrive moves a dead-letter queue's messages back to the queue they came from.
	Redrive(ctx context.Context, target Target, deadLetterARN string) error
}

type EventDestination struct {
	Name       string
	TopicARN   string
	EventTypes []string
}

type QueueSpec struct {
	Name              string
	DeadLetterARN     string
	PublisherTopicARN string
}

type QueueRef struct {
	URL string `json:"url"`
	ARN string `json:"arn"`
}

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

// StepError fails a workflow step at once on a missing permission, which won't fix itself, and retries a
// throttled one later rather than holding a worker.
func StepError(err error) error {
	var denied *AccessDenied
	var throttled *ThrottledError
	switch {
	case errors.As(err, &denied):
		return workflow.Fatal(err)
	case errors.As(err, &throttled):
		return workflow.RetryAfter(5*time.Second, err)
	}

	return err
}

type CallerIdentity struct {
	AccountID string `json:"account_id"`
	ARN       string `json:"arn"`
}

type SesAccount struct {
	ProductionAccess  bool           `json:"production_access"`
	SendingEnabled    bool           `json:"sending_enabled"`
	EnforcementStatus string         `json:"enforcement_status"`
	Max24h            float64        `json:"max_24h"`
	MaxRate           float64        `json:"max_rate"`
	Sent24h           float64        `json:"sent_24h"`
	Review            *AccountReview `json:"review"`
}

type AccountReview struct {
	CaseID string       `json:"case_id"`
	Status ReviewStatus `json:"status"`
}

type ReviewStatus string

const (
	ReviewPending ReviewStatus = "pending"
	ReviewGranted ReviewStatus = "granted"
	ReviewDenied  ReviewStatus = "denied"
	ReviewFailed  ReviewStatus = "failed"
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

// TenantResource is a configuration set or an identity that belongs to an SES tenant.
type TenantResource struct {
	Kind TenantResourceKind
	Name string
}

type TenantResourceKind string

const (
	ConfigurationSet TenantResourceKind = "configuration_set"
	IdentityResource TenantResourceKind = "identity"
)

// TenantSending is a tenant's sending status. Reinstated resumes a tenant while findings are still open; Enabled
// lets the reputation policy pause it again.
type TenantSending string

const (
	SendingEnabled    TenantSending = "enabled"
	SendingDisabled   TenantSending = "disabled"
	SendingReinstated TenantSending = "reinstated"
)

// TenantStatus is what we set, and what AWS set: a tenant AWS disabled stays disabled whatever we do.
type TenantStatus struct {
	Customer TenantSending
	AWS      TenantSending
}

func (s TenantStatus) Sending() bool {
	return s.Customer != SendingDisabled && s.AWS != SendingDisabled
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
	Tenant           string
	Tags             [][2]string
	Headers          [][2]string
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

type QueueMessage struct {
	MessageID     string
	ReceiptHandle string
	Body          string
}

// Driver is everything Sesame asks of AWS.
type Driver interface {
	Identity
	SES
	EventQueue
}
