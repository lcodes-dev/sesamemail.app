// Package fake answers AWS calls in-process, so Sesame runs end to end without an AWS account.
package fake

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/str"

	"app/aws"
	"app/dns"
)

const (
	AccountID         = "123456789012"
	verificationDelay = 20 * time.Second
	reviewDelay       = time.Minute
	dkimZone          = "dkim.amazonses.com"
	visibilityTimeout = time.Minute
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
	deniedIn            map[key]bool // keyed by region and operation, as broken is
	broken              map[key]bool // operations that fail in one region, keyed by region and operation
	failNext            map[string]int
	withoutWorkload     bool
	root                bool
	identities          map[key]*identity
	configurationSets   map[key]map[string]aws.EventDestination
	queues              map[string][]aws.QueueMessage // keyed by queue URL
	inFlight            map[string]inFlight
	reviews             map[string]review
	accountSuppressions map[string][]aws.AccountSuppression
	sent                []aws.OutgoingEmail
	// sent24h counts recipients by region, as SES counts them against the daily quota.
	sent24h        map[string]float64
	activeRuleSets map[string]string
	receiptRules   map[key][]aws.ReceiptRule
	objects        map[key][]byte
	// published are DNS answers the customer has outside Sesame, such as a mail provider's MX, keyed by type and host.
	published map[key][]string
}

type key struct{ region, name string }

type identity struct {
	created          time.Time
	configurationSet string
	mailFromDomain   string
}

// published stands in for the customer publishing the records and SES seeing them.
func (i *identity) published(now time.Time, name string) bool {
	return !strings.Contains(name, "fail") && now.Sub(i.created) >= verificationDelay
}

type review struct {
	requested time.Time
	denied    bool
}

// status stands in for AWS support reading the request; a website containing "fail" is turned down.
func (r review) status(now time.Time) aws.ReviewStatus {
	switch {
	case now.Sub(r.requested) < reviewDelay:
		return aws.ReviewPending
	case r.denied:
		return aws.ReviewDenied
	}

	return aws.ReviewGranted
}

type inFlight struct {
	queueURL string
	message  aws.QueueMessage
	received time.Time
}

func New(productionRegion string, throttle func(ctx context.Context, target aws.Target) error) *AWS {
	return &AWS{
		productionRegion:    productionRegion,
		throttle:            throttle,
		denied:              map[string]bool{},
		deniedIn:            map[key]bool{},
		broken:              map[key]bool{},
		failNext:            map[string]int{},
		identities:          map[key]*identity{},
		configurationSets:   map[key]map[string]aws.EventDestination{},
		queues:              map[string][]aws.QueueMessage{},
		inFlight:            map[string]inFlight{},
		reviews:             map[string]review{},
		accountSuppressions: map[string][]aws.AccountSuppression{},
		sent24h:             map[string]float64{},
		activeRuleSets:      map[string]string{},
		receiptRules:        map[key][]aws.ReceiptRule{},
		objects:             map[key][]byte{},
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

// DenyIn denies an operation in one region only, as a policy scoped to regions would; AllowIn lifts it.
func (f *AWS) DenyIn(region, operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.deniedIn[key{region, operation}] = true
}

func (f *AWS) AllowIn(region, operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.deniedIn, key{region, operation})
}

// BreakIn makes every call to operation in region fail, as an outage in that one region would.
func (f *AWS) BreakIn(region, operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.broken[key{region, operation}] = true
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

// Deliver stands in for SNS delivering a message to one of this account's queues, such as CloudFormation
// posting a custom-resource request to Sesame's onboarding topic.
func (f *AWS) Deliver(region, queue string, message any) {
	body := map[string]any{
		"Type":      "Notification",
		"MessageId": str.UUID7(),
		"TopicArn":  fmt.Sprintf("arn:aws:sns:%s:%s:%s", region, AccountID, queue),
		"Message":   string(must(json.Marshal(message))),
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	url := QueueURL(region, queue)
	f.queues[url] = append(f.queues[url], aws.QueueMessage{MessageID: str.UUID7(), Body: string(must(json.Marshal(body)))})
}

// ReceiveEmail stands in for someone emailing recipient: SES receives it when a receipt rule covers the
// recipient's domain, as the real one would once its MX points at SES. Headers like X-Fake-Spam: yes pick the
// verdicts.
func (f *AWS) ReceiveEmail(region, recipient, raw string) bool {
	_, domain, _ := strings.Cut(strings.ToLower(recipient), "@")
	rule, ok := f.ruleFor(region, domain)
	if !ok {
		return false
	}

	objectKey := rule.Prefix + str.UUID7()
	f.mu.Lock()
	f.objects[key{rule.Bucket, objectKey}] = []byte(raw)
	f.mu.Unlock()
	verdict := func(header string) map[string]any {
		if strings.Contains(raw, header) {
			return map[string]any{"status": "FAIL"}
		}
		return map[string]any{"status": "PASS"}
	}
	f.Deliver(region, inbound, map[string]any{
		"notificationType": "Received",
		"receipt": map[string]any{
			"recipients":   []string{recipient},
			"spamVerdict":  verdict("X-Fake-Spam:"),
			"virusVerdict": verdict("X-Fake-Virus:"),
			"spfVerdict":   verdict("X-Fake-Spf-Fail:"),
			"dkimVerdict":  verdict("X-Fake-Dkim-Fail:"),
			"dmarcVerdict": verdict("X-Fake-Dmarc-Fail:"),
			"action":       map[string]any{"type": "S3", "topicArn": rule.TopicARN, "bucketName": rule.Bucket, "objectKey": objectKey},
		},
		"mail": map[string]any{"messageId": str.UUID7(), "destination": []string{recipient}},
	})

	return true
}

func (f *AWS) ruleFor(region, domain string) (aws.ReceiptRule, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	set, ok := f.activeRuleSets[region]
	if !ok {
		return aws.ReceiptRule{}, false
	}
	for _, rule := range f.receiptRules[key{region, set}] {
		if slices.Contains(rule.Recipients, domain) {
			return rule, true
		}
	}

	return aws.ReceiptRule{}, false
}

// ReceiptRule is the rule of that name in the region's active rule set.
func (f *AWS) ReceiptRule(region, name string) (aws.ReceiptRule, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, rule := range f.receiptRules[key{region, f.activeRuleSets[region]}] {
		if rule.Name == name {
			return rule, true
		}
	}

	return aws.ReceiptRule{}, false
}

// WithActiveRuleSet stands in for an account that already received email with a rule set of its own.
// Publish answers DNS lookups of the record type at host with value, as a record the customer keeps elsewhere would.
func (f *AWS) Publish(recordType dns.Type, host, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.published == nil {
		f.published = map[key][]string{}
	}
	f.published[key{string(recordType), host}] = append(f.published[key{string(recordType), host}], value)
}

func (f *AWS) WithActiveRuleSet(region, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.activeRuleSets[region] = name
}

// QueueURL is where the fake keeps a queue's messages.
func QueueURL(region, name string) string {
	return fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/%s", region, AccountID, name)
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
	if f.broken[key{target.Region, operation}] {
		return fmt.Errorf("%s in %s: service unavailable", operation, target.Region)
	}
	if f.failNext[operation] > 0 {
		f.failNext[operation]--
		return fmt.Errorf("%s: internal failure", operation)
	}

	return nil
}

func (f *AWS) identity(now time.Time, target aws.Target, name string) *aws.EmailIdentity {
	stored, ok := f.identities[key{target.Region, name}]
	if !ok {
		return nil
	}

	verified := stored.published(now, name)
	dkim, mailFrom := aws.DkimPending, aws.MailFromPending
	switch {
	case verified:
		dkim, mailFrom = aws.DkimSuccess, aws.MailFromSuccess
	case strings.Contains(name, "fail"):
		dkim, mailFrom = aws.DkimFailed, aws.MailFromFailed
	}

	found := &aws.EmailIdentity{
		Name:             name,
		Verified:         verified,
		DkimStatus:       dkim,
		DkimZone:         dkimZone,
		ConfigurationSet: stored.configurationSet,
		MailFromDomain:   stored.mailFromDomain,
	}
	if !strings.Contains(name, "@") {
		found.DkimTokens = dkimTokens(name)
	}
	if stored.mailFromDomain != "" {
		found.MailFromStatus = mailFrom
	}

	return found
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

func (f *AWS) Account(ctx context.Context, target aws.Target) (aws.SesAccount, error) {
	if err := f.call(ctx, "ses:GetAccount", target); err != nil {
		return aws.SesAccount{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	production := target.Region == f.productionRegion
	var accountReview *aws.AccountReview
	if review, ok := f.reviews[target.Region]; ok {
		accountReview = &aws.AccountReview{CaseID: caseID(target.Region), Status: review.status(date.Now(ctx))}
		production = production || accountReview.Status == aws.ReviewGranted
	}

	account := aws.SesAccount{
		ProductionAccess:  production,
		SendingEnabled:    true,
		EnforcementStatus: "HEALTHY",
		Max24h:            200,
		MaxRate:           1,
		Sent24h:           f.sent24h[target.Region],
		Review:            accountReview,
	}
	if production {
		account.Max24h, account.MaxRate = 50_000, 14
	}

	return account, nil
}

func (f *AWS) RequestProductionAccess(ctx context.Context, target aws.Target, request aws.ProductionAccessRequest) error {
	if err := f.call(ctx, "ses:PutAccountDetails", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := date.Now(ctx)
	if review, ok := f.reviews[target.Region]; ok && review.status(now) == aws.ReviewPending {
		return nil
	}
	f.reviews[target.Region] = review{requested: now, denied: strings.Contains(request.WebsiteURL, "fail")}

	return nil
}

func (f *AWS) EnableAccountSuppression(ctx context.Context, target aws.Target) error {
	return f.call(ctx, "ses:PutAccountSuppressionAttributes", target)
}

func (f *AWS) CreateConfigurationSet(ctx context.Context, target aws.Target, name string) error {
	if err := f.call(ctx, "ses:CreateConfigurationSet", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.configurationSets[key{target.Region, name}]; !ok {
		f.configurationSets[key{target.Region, name}] = map[string]aws.EventDestination{}
	}

	return nil
}

func (f *AWS) PutEventDestination(ctx context.Context, target aws.Target, configurationSet string, destination aws.EventDestination) error {
	if err := f.call(ctx, "ses:GetConfigurationSetEventDestinations", target); err != nil {
		return err
	}

	f.mu.Lock()
	destinations, ok := f.configurationSets[key{target.Region, configurationSet}]
	existing, exists := destinations[destination.Name]
	f.mu.Unlock()

	operation := "ses:CreateConfigurationSetEventDestination"
	switch {
	case !ok:
		return fmt.Errorf("NotFoundException: configuration set %s does not exist", configurationSet)
	case exists && sameDestination(existing, destination):
		return nil
	case exists:
		operation = "ses:UpdateConfigurationSetEventDestination"
	}

	if err := f.call(ctx, operation, target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	destinations[destination.Name] = destination

	return nil
}

func (f *AWS) CreateEmailIdentity(ctx context.Context, target aws.Target, name, configurationSet string) (aws.EmailIdentity, error) {
	if err := f.call(ctx, "ses:CreateEmailIdentity", target); err != nil {
		return aws.EmailIdentity{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	name = strings.ToLower(name)
	now := date.Now(ctx)
	if _, ok := f.identities[key{target.Region, name}]; !ok {
		f.identities[key{target.Region, name}] = &identity{created: now, configurationSet: configurationSet}
	}

	return *f.identity(now, target, name), nil
}

func (f *AWS) EmailIdentity(ctx context.Context, target aws.Target, name string) (*aws.EmailIdentity, error) {
	if err := f.call(ctx, "ses:GetEmailIdentity", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.identity(date.Now(ctx), target, strings.ToLower(name)), nil
}

func (f *AWS) EmailIdentities(ctx context.Context, target aws.Target) ([]aws.ListedIdentity, error) {
	if err := f.call(ctx, "ses:ListEmailIdentities", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := date.Now(ctx)
	listed := []aws.ListedIdentity{}
	for key := range f.identities {
		if key.region == target.Region {
			found := f.identity(now, target, key.name)
			listed = append(listed, aws.ListedIdentity{Name: found.Name, Verified: found.Verified})
		}
	}
	slices.SortFunc(listed, func(a, b aws.ListedIdentity) int { return strings.Compare(a.Name, b.Name) })

	return listed, nil
}

func (f *AWS) PutMailFrom(ctx context.Context, target aws.Target, name, mailFromDomain string) error {
	return f.updateIdentity(ctx, "ses:PutEmailIdentityMailFromAttributes", target, name, func(identity *identity) {
		identity.mailFromDomain = mailFromDomain
	})
}

func (f *AWS) PutIdentityConfigurationSet(ctx context.Context, target aws.Target, name, configurationSet string) error {
	return f.updateIdentity(ctx, "ses:PutEmailIdentityConfigurationSetAttributes", target, name, func(identity *identity) {
		identity.configurationSet = configurationSet
	})
}

func (f *AWS) updateIdentity(ctx context.Context, operation string, target aws.Target, name string, update func(*identity)) error {
	if err := f.call(ctx, operation, target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	identity, ok := f.identities[key{target.Region, strings.ToLower(name)}]
	if !ok {
		return fmt.Errorf("NotFoundException: %s", name)
	}
	update(identity)

	return nil
}

func (f *AWS) DeleteEmailIdentity(ctx context.Context, target aws.Target, name string) error {
	if err := f.call(ctx, "ses:DeleteEmailIdentity", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.identities, key{target.Region, strings.ToLower(name)})

	return nil
}

func (f *AWS) AccountSuppressions(ctx context.Context, target aws.Target) ([]aws.AccountSuppression, error) {
	if err := f.call(ctx, "ses:ListSuppressedDestinations", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.accountSuppressions[target.Region]), nil
}

// SendEmail answers as SES would. A denied send is SES's own refusal; any other failure stands in for one that
// never reached SES.
func (f *AWS) SendEmail(ctx context.Context, target aws.Target, email aws.OutgoingEmail) (aws.SendOutcome, error) {
	if err := f.call(ctx, "ses:SendEmail", target); errors.As(err, new(*aws.AccessDenied)) {
		return aws.SendOutcome{Kind: aws.Rejected, Code: "AccessDeniedException", Message: err.Error()}, nil
	} else if err != nil {
		return aws.SendOutcome{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	var first string
	if len(email.To) > 0 {
		first = email.To[0]
	}
	switch {
	case strings.Contains(first, "+timeout"):
		return aws.SendOutcome{Kind: aws.TimedOut}, nil
	case strings.Contains(first, "+quota"):
		return aws.SendOutcome{Kind: aws.Blocked, Code: "LimitExceededException", Message: "Daily message quota exceeded."}, nil
	case strings.Contains(first, "+paused"):
		return aws.SendOutcome{Kind: aws.Blocked, Code: "SendingPausedException", Message: "Sending is paused for this account."}, nil
	case strings.Contains(first, "+throttle"):
		return aws.SendOutcome{Kind: aws.Throttled}, nil
	case strings.Contains(first, "+error"):
		return aws.SendOutcome{Kind: aws.ServerError, Message: "Service unavailable"}, nil
	case strings.Contains(first, "+noid"):
		return aws.SendOutcome{Kind: aws.AcceptedWithoutID}, nil
	case strings.Contains(first, "+reject"):
		return aws.SendOutcome{Kind: aws.Rejected, Code: "MessageRejected", Message: "Email address is not verified."}, nil
	}

	now := date.Now(ctx)
	messageID := "fake-" + str.UUID7()
	url := QueueURL(target.Region, events)
	queue := append(f.queues[url], notification(now, target, email, messageID, "Send", nil))
	for _, recipient := range email.Recipients() {
		eventType, detail := outcomeFor(now, recipient)
		queue = append(queue, notification(now, target, email, messageID, eventType, detail))
		if strings.Contains(recipient, "+open") {
			queue = append(queue, notification(now, target, email, messageID, "Open", map[string]any{"open": map[string]any{"timestamp": timestampOf(now)}}))
		}

		if reason := suppressionReason[eventType]; reason != "" {
			f.accountSuppressions[target.Region] = append(f.accountSuppressions[target.Region], aws.AccountSuppression{Email: recipient, Reason: reason})
		}
	}
	f.queues[url] = queue
	f.sent = append(f.sent, email)
	f.sent24h[target.Region] += float64(len(email.Recipients()))

	return aws.SendOutcome{Kind: aws.Accepted, MessageID: messageID}, nil
}

var suppressionReason = map[string]string{"Bounce": "BOUNCE", "Complaint": "COMPLAINT"}

func (f *AWS) CreateTopic(ctx context.Context, target aws.Target, name string) (string, error) {
	return fmt.Sprintf("arn:aws:sns:%s:%s:%s", target.Region, AccountID, name), f.call(ctx, "sns:CreateTopic", target)
}

func (f *AWS) OpenTopic(ctx context.Context, target aws.Target, _ string) error {
	return f.call(ctx, "sns:SetTopicAttributes", target)
}

func (f *AWS) CreateQueue(ctx context.Context, target aws.Target, queue aws.QueueSpec) (aws.QueueRef, error) {
	return aws.QueueRef{
		URL: QueueURL(target.Region, queue.Name),
		ARN: fmt.Sprintf("arn:aws:sqs:%s:%s:%s", target.Region, AccountID, queue.Name),
	}, f.call(ctx, "sqs:CreateQueue", target)
}

func (f *AWS) Subscribe(ctx context.Context, target aws.Target, topicARN, _ string) (string, error) {
	return topicARN + ":" + str.UUID7(), f.call(ctx, "sns:Subscribe", target)
}

func (f *AWS) Receive(ctx context.Context, target aws.Target, queueURL string, max int, _ time.Duration) ([]aws.QueueMessage, error) {
	if err := f.call(ctx, "sqs:ReceiveMessage", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := date.Now(ctx)
	for handle, message := range f.inFlight {
		if now.Sub(message.received) >= visibilityTimeout {
			delete(f.inFlight, handle)
			f.queues[message.queueURL] = append(f.queues[message.queueURL], message.message)
		}
	}

	queue := f.queues[queueURL]
	messages := slices.Clone(queue[:min(max, len(queue))])
	f.queues[queueURL] = queue[len(messages):]

	for i := range messages {
		messages[i].ReceiptHandle = str.Random(32)
		f.inFlight[messages[i].ReceiptHandle] = inFlight{queueURL: queueURL, message: messages[i], received: now}
	}

	return messages, nil
}

func (f *AWS) Depth(ctx context.Context, target aws.Target, queueURL string) (int64, error) {
	if err := f.call(ctx, "sqs:GetQueueAttributes", target); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	return int64(len(f.queues[queueURL])), nil
}

func (f *AWS) Redrive(ctx context.Context, target aws.Target, _ string) error {
	return f.call(ctx, "sqs:StartMessageMoveTask", target)
}

func (f *AWS) Delete(ctx context.Context, target aws.Target, _ string, receiptHandles []string) error {
	if err := f.call(ctx, "sqs:DeleteMessageBatch", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, handle := range receiptHandles {
		delete(f.inFlight, handle)
	}

	return nil
}

// Lookup answers with the records of every domain the customer has "published", as DNS would.
func (f *AWS) Lookup(ctx context.Context, recordType dns.Type, host string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	host = strings.ToLower(strings.TrimSuffix(host, "."))
	now := date.Now(ctx)

	answers := slices.Clone(f.published[key{string(recordType), host}])
	for key, identity := range f.identities {
		if strings.Contains(key.name, "@") || !identity.published(now, key.name) {
			continue
		}

		for _, record := range dns.Expected(key.name, key.region, dkimTokens(key.name), dkimZone) {
			if record.Type != recordType || record.Host != host {
				continue
			}
			if identity.mailFromDomain == "" && record.Host == dns.MailFrom(key.name) {
				continue
			}

			if record.Priority != nil {
				answers = append(answers, fmt.Sprintf("%d %s", *record.Priority, record.Value))
			} else {
				answers = append(answers, record.Value)
			}
		}
	}

	return answers, nil
}

func sameDestination(a, b aws.EventDestination) bool {
	return a.Name == b.Name && a.TopicARN == b.TopicARN && slices.Equal(a.EventTypes, b.EventTypes)
}

func caseID(region string) string {
	return hashed("case:"+region, 5)
}

func caller() aws.CallerIdentity {
	return aws.CallerIdentity{AccountID: AccountID, ARN: "arn:aws:iam::" + AccountID + ":role/sesame"}
}

func dkimTokens(name string) []string {
	tokens := make([]string, 3)
	for i := range tokens {
		tokens[i] = hashed(fmt.Sprintf("%s:%d", name, i), 16)
	}

	return tokens
}

func hashed(value string, bytes int) string {
	sum := sha256.Sum256([]byte(value))

	return hex.EncodeToString(sum[:bytes])
}

func outcomeFor(now time.Time, recipient string) (string, map[string]any) {
	timestamp := timestampOf(now)

	if strings.Contains(recipient, "bounce") || strings.HasPrefix(recipient, "suppressionlist@") {
		subType := "General"
		if strings.HasPrefix(recipient, "suppressionlist@") {
			subType = "OnAccountSuppressionList"
		}

		return "Bounce", map[string]any{"bounce": map[string]any{
			"bounceType":        "Permanent",
			"bounceSubType":     subType,
			"bouncedRecipients": []any{map[string]any{"emailAddress": recipient}},
			"timestamp":         timestamp,
		}}
	}

	if strings.Contains(recipient, "complaint") {
		return "Complaint", map[string]any{"complaint": map[string]any{
			"complainedRecipients": []any{map[string]any{"emailAddress": recipient}},
			"timestamp":            timestamp,
		}}
	}

	return "Delivery", map[string]any{"delivery": map[string]any{"recipients": []string{recipient}, "timestamp": timestamp}}
}

func notification(now time.Time, target aws.Target, email aws.OutgoingEmail, messageID, eventType string, detail map[string]any) aws.QueueMessage {
	tags := map[string]any{"ses:configuration-set": []string{email.ConfigurationSet}}
	for _, tag := range email.Tags {
		tags[tag[0]] = []string{tag[1]}
	}

	event := map[string]any{
		"eventType": eventType,
		"mail": map[string]any{
			"timestamp":   timestampOf(now),
			"messageId":   messageID,
			"source":      email.From,
			"destination": email.Recipients(),
			"tags":        tags,
		},
	}
	for name, value := range detail {
		event[name] = value
	}

	body := map[string]any{
		"Type":      "Notification",
		"MessageId": str.UUID7(),
		"TopicArn":  fmt.Sprintf("arn:aws:sns:%s:%s:sesame-events", target.Region, AccountID),
		"Message":   string(must(json.Marshal(event))),
		"Timestamp": timestampOf(now),
	}

	return aws.QueueMessage{MessageID: str.UUID7(), Body: string(must(json.Marshal(body)))}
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

func (f *AWS) CreateInboundBucket(ctx context.Context, target aws.Target, _, _ string) error {
	return f.call(ctx, "s3:CreateBucket", target)
}

func (f *AWS) AllowSesPublish(ctx context.Context, target aws.Target, _, _ string) error {
	return f.call(ctx, "sns:SetTopicAttributes", target)
}

func (f *AWS) ActiveRuleSet(ctx context.Context, target aws.Target) (string, error) {
	if err := f.call(ctx, "ses:DescribeActiveReceiptRuleSet", target); err != nil {
		return "", err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.activeRuleSets[target.Region], nil
}

func (f *AWS) ActivateRuleSet(ctx context.Context, target aws.Target, name string) error {
	if err := f.call(ctx, "ses:SetActiveReceiptRuleSet", target); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.activeRuleSets[target.Region] = name

	return nil
}

func (f *AWS) PutReceiptRule(ctx context.Context, target aws.Target, ruleSet string, rule aws.ReceiptRule) error {
	if err := f.call(ctx, "ses:CreateReceiptRule", target); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	set := key{target.Region, ruleSet}
	f.receiptRules[set] = append(slices.DeleteFunc(f.receiptRules[set], func(existing aws.ReceiptRule) bool {
		return existing.Name == rule.Name
	}), rule)

	return nil
}

func (f *AWS) DeleteReceiptRule(ctx context.Context, target aws.Target, ruleSet, name string) error {
	if err := f.call(ctx, "ses:DeleteReceiptRule", target); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	set := key{target.Region, ruleSet}
	f.receiptRules[set] = slices.DeleteFunc(f.receiptRules[set], func(rule aws.ReceiptRule) bool { return rule.Name == name })

	return nil
}

func (f *AWS) InboundObject(ctx context.Context, target aws.Target, bucket, objectKey string) ([]byte, error) {
	if err := f.call(ctx, "s3:GetObject", target); err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	object, ok := f.objects[key{bucket, objectKey}]
	if !ok {
		return nil, fmt.Errorf("NoSuchKey: %s", objectKey)
	}

	return object, nil
}
