// Package fake answers AWS calls in-process, so Sesame runs end to end without an AWS account.
package fake

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"app/aws"
)

const (
	AccountID         = "123456789012"
	verificationDelay = 20 * time.Second
	reviewDelay       = time.Minute
	dkimZone          = "dkim.amazonses.com"
	events            = "sesame-events"
	inbound           = "sesame-inbound"
)

// AWS keeps everything it was asked to create in memory. Throttle stands in front of SES control-plane calls, as
// it would for the real driver.
type AWS struct {
	productionRegion string
	throttle         func(ctx context.Context, target aws.Target) error

	mu                  sync.Mutex
	calls               []string
	denied              map[string]bool
	deniedIn            map[key]bool // keyed by region and operation
	disabledRegions     map[string]bool
	failNext            map[string]int
	withoutWorkload     bool
	root                bool
	identities          map[key]*identity
	configurationSets   map[key]map[string]aws.EventDestination
	notifications       map[key][]aws.SNSMessage
	confirmedURLs       []string
	unsubscribedARNs    []string
	unsubscribedURLs    []string
	reviews             map[string]review
	accountSuppressions map[string][]aws.AccountSuppression
	pools               map[key]bool
	deliveries          map[key]aws.Delivery
	validated           map[key]bool
	trackedAt           map[key]string
	sent                []aws.OutgoingEmail
	// sent24h counts recipients by region, as SES counts them against the daily quota.
	sent24h        map[string]float64
	activeRuleSets map[string]string
	receiptRules   map[key][]aws.ReceiptRule
	objects        map[key]object
	// subscriptions are the ARNs of webhook endpoints, by topic and address.
	subscriptions map[key]string
	// keepDays is how long each bucket keeps received email.
	keepDays map[string]int
	// published are DNS answers the customer has outside Sesame, such as a mail provider's MX, keyed by type and host.
	published map[key][]string
	// sendUsers are the IAM users created under /sesame-send/ for direct sending.
	sendUsers         map[string]aws.SendCredentials
	withoutSendPolicy bool
}

type key struct{ region, name string }

// object is a received email in its bucket.
type object struct {
	body     []byte
	storedAt time.Time
}

func New(productionRegion string, throttle func(ctx context.Context, target aws.Target) error) *AWS {
	return &AWS{
		productionRegion:    productionRegion,
		throttle:            throttle,
		denied:              map[string]bool{},
		deniedIn:            map[key]bool{},
		disabledRegions:     map[string]bool{},
		failNext:            map[string]int{},
		identities:          map[key]*identity{},
		configurationSets:   map[key]map[string]aws.EventDestination{},
		notifications:       map[key][]aws.SNSMessage{},
		reviews:             map[string]review{},
		accountSuppressions: map[string][]aws.AccountSuppression{},
		pools:               map[key]bool{},
		deliveries:          map[key]aws.Delivery{},
		validated:           map[key]bool{},
		trackedAt:           map[key]string{},
		sent24h:             map[string]float64{},
		activeRuleSets:      map[string]string{},
		receiptRules:        map[key][]aws.ReceiptRule{},
		objects:             map[key]object{},
		subscriptions:       map[key]string{},
		keepDays:            map[string]int{},
		sendUsers:           map[string]aws.SendCredentials{},
	}
}

// Sent is every email SES accepted, in order.
func (f *AWS) Sent() []aws.OutgoingEmail {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.sent)
}

func (f *AWS) CallsTo(operation string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	count := 0
	for _, call := range f.calls {
		if call == operation {
			count++
		}
	}

	return count
}

func (f *AWS) EventDestination(region, configurationSet, name string) (aws.EventDestination, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	destination, ok := f.configurationSets[key{region, configurationSet}][name]

	return destination, ok
}

func (f *AWS) Deny(operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.denied[operation] = true
}

// Allow lifts a Deny, as a policy update would.
func (f *AWS) Allow(operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.denied, operation)
}

// DenyIn denies an operation in one region only, as a policy scoped to regions would.
func (f *AWS) DenyIn(region, operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.deniedIn[key{region, operation}] = true
}

// DisableRegion marks an opt-in AWS region as disabled in the account.
func (f *AWS) DisableRegion(region string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.disabledRegions[region] = true
}

// FailNext makes the next times calls to operation fail.
func (f *AWS) FailNext(operation string, times int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failNext[operation] += times
}

func (f *AWS) WithoutWorkloadCredentials() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.withoutWorkload = true
}

// AsRoot makes the credentials from now on belong to the account's root user.
func (f *AWS) AsRoot() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.root = true
}

func (f *AWS) CallerIdentity(ctx context.Context, target aws.Target) (aws.CallerIdentity, error) {
	if err := f.call(ctx, "sts:GetCallerIdentity", target); err != nil {
		return aws.CallerIdentity{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.root {
		return aws.CallerIdentity{AccountID: AccountID, ARN: "arn:aws:iam::" + AccountID + ":root"}, nil
	}

	return caller(), nil
}

func (f *AWS) WorkloadIdentity(context.Context) (*aws.CallerIdentity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.withoutWorkload {
		return nil, nil
	}

	return new(caller()), nil
}

// call throttles, records and authorizes an operation. The caller locks f afterwards for its own state.
func (f *AWS) call(ctx context.Context, operation string, target aws.Target) error {
	if strings.HasPrefix(operation, "ses:") && operation != "ses:SendEmail" {
		if err := f.throttle(ctx, target); err != nil {
			return err
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, operation)
	if f.denied[operation] || f.deniedIn[key{target.Region, operation}] {
		return &aws.AccessDenied{Action: operation}
	}
	if f.failNext[operation] > 0 {
		f.failNext[operation]--
		return fmt.Errorf("%s: internal failure", operation)
	}

	return nil
}

func caller() aws.CallerIdentity {
	return aws.CallerIdentity{AccountID: AccountID, ARN: "arn:aws:iam::" + AccountID + ":role/sesame"}
}

func hashed(value string, bytes int) string {
	sum := sha256.Sum256([]byte(value))

	return hex.EncodeToString(sum[:bytes])
}

func timestampOf(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// must is for encoding maps of strings, which can't fail.
func must(encoded []byte, err error) []byte {
	if err != nil {
		panic(err)
	}

	return encoded
}
