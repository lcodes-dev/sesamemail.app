// Package fake answers AWS calls in-process, so Sesame runs end to end without an AWS account.
package fake

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/str"

	"app/services/aws"
	"app/services/dns"
)

const (
	AccountID         = "123456789012"
	verificationDelay = 20 * time.Second
	reviewDelay       = time.Minute
	dkimZone          = "dkim.amazonses.com"
	visibilityTimeout = time.Minute
)

// AWS keeps everything it was asked to create in memory. Throttle stands in front of SES control-plane calls, as
// it would for the real driver.
type AWS struct {
	productionRegion string
	throttle         func(ctx context.Context, target aws.Target) error

	mu                  sync.Mutex
	calls               []string
	denied              map[string]bool
	withoutWorkload     bool
	identities          map[key]*identity
	configurationSets   map[key]map[string]aws.EventDestination
	queues              map[string][]aws.QueueMessage
	inFlight            map[string]inFlight
	reviews             map[string]review
	accountSuppressions map[string][]aws.AccountSuppression
	tenants             map[string]*tenant
	sent                []aws.OutgoingEmail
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
	region   string
	message  aws.QueueMessage
	received time.Time
}

type tenant struct {
	associations     []aws.TenantResource
	reputationPolicy string
	status           aws.TenantStatus
}

func New(productionRegion string, throttle func(ctx context.Context, target aws.Target) error) *AWS {
	return &AWS{
		productionRegion:    productionRegion,
		throttle:            throttle,
		denied:              map[string]bool{},
		identities:          map[key]*identity{},
		configurationSets:   map[key]map[string]aws.EventDestination{},
		queues:              map[string][]aws.QueueMessage{},
		inFlight:            map[string]inFlight{},
		reviews:             map[string]review{},
		accountSuppressions: map[string][]aws.AccountSuppression{},
		tenants:             map[string]*tenant{},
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

func (f *AWS) TenantAssociations(region, name string) []aws.TenantResource {
	f.mu.Lock()
	defer f.mu.Unlock()

	if tenant, ok := f.tenants[tenantARN(region, name)]; ok {
		return slices.Clone(tenant.associations)
	}

	return nil
}

func (f *AWS) TenantReputationPolicy(region, name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()

	if tenant, ok := f.tenants[tenantARN(region, name)]; ok {
		return tenant.reputationPolicy
	}

	return ""
}

func (f *AWS) TenantSending(region, name string) (aws.TenantStatus, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if tenant, ok := f.tenants[tenantARN(region, name)]; ok {
		return tenant.status, true
	}

	return aws.TenantStatus{}, false
}

// DisableTenantByAWS stands in for AWS pausing a tenant on its own, which only AWS can undo.
func (f *AWS) DisableTenantByAWS(region, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if tenant, ok := f.tenants[tenantARN(region, name)]; ok {
		tenant.status.AWS = aws.SendingDisabled
	}
}

func (f *AWS) Deny(operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.denied[operation] = true
}

func (f *AWS) WithoutWorkloadCredentials() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.withoutWorkload = true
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
	if f.denied[operation] {
		return &aws.AccessDenied{Action: operation}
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
	return caller(), f.call(ctx, "sts:GetCallerIdentity", target)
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

	name = strings.ToLower(name)
	resource := aws.TenantResource{Kind: aws.IdentityResource, Name: name}
	for arn, tenant := range f.tenants {
		if strings.HasPrefix(arn, "arn:aws:ses:"+target.Region+":") && slices.Contains(tenant.associations, resource) {
			return fmt.Errorf("ConflictException: %s is still associated with a tenant", name)
		}
	}
	delete(f.identities, key{target.Region, name})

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

func (f *AWS) CreateTenant(ctx context.Context, target aws.Target, name string) (string, error) {
	if err := f.call(ctx, "ses:CreateTenant", target); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	arn := tenantARN(target.Region, name)
	if _, ok := f.tenants[arn]; !ok {
		f.tenants[arn] = &tenant{
			reputationPolicy: "standard",
			status:           aws.TenantStatus{Customer: aws.SendingEnabled, AWS: aws.SendingEnabled},
		}
	}

	return arn, nil
}

func (f *AWS) AssociateWithTenant(ctx context.Context, target aws.Target, name string, resource aws.TenantResource) error {
	return f.updateTenant(ctx, "ses:CreateTenantResourceAssociation", target, tenantARN(target.Region, name), func(tenant *tenant) {
		if !slices.Contains(tenant.associations, resource) {
			tenant.associations = append(tenant.associations, resource)
		}
	})
}

func (f *AWS) DissociateFromTenant(ctx context.Context, target aws.Target, name string, resource aws.TenantResource) error {
	return f.updateTenant(ctx, "ses:DeleteTenantResourceAssociation", target, tenantARN(target.Region, name), func(tenant *tenant) {
		tenant.associations = slices.DeleteFunc(tenant.associations, func(associated aws.TenantResource) bool {
			return associated == resource
		})
	})
}

func (f *AWS) PutTenantReputationPolicy(ctx context.Context, target aws.Target, arn, policy string) error {
	return f.updateTenant(ctx, "ses:UpdateReputationEntityPolicy", target, arn, func(tenant *tenant) {
		tenant.reputationPolicy = policy
	})
}

func (f *AWS) SetTenantSending(ctx context.Context, target aws.Target, arn string, sending aws.TenantSending) error {
	return f.updateTenant(ctx, "ses:UpdateReputationEntityCustomerManagedStatus", target, arn, func(tenant *tenant) {
		tenant.status.Customer = sending
	})
}

func (f *AWS) TenantStatus(ctx context.Context, target aws.Target, arn string) (aws.TenantStatus, error) {
	var status aws.TenantStatus
	err := f.updateTenant(ctx, "ses:GetReputationEntity", target, arn, func(tenant *tenant) {
		status = tenant.status
	})

	return status, err
}

func (f *AWS) updateTenant(ctx context.Context, operation string, target aws.Target, arn string, update func(*tenant)) error {
	if err := f.call(ctx, operation, target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	tenant, ok := f.tenants[arn]
	if !ok {
		return fmt.Errorf("NotFoundException: tenant %s", arn)
	}
	update(tenant)

	return nil
}

func (f *AWS) SendEmail(ctx context.Context, target aws.Target, email aws.OutgoingEmail) aws.SendOutcome {
	if err := f.call(ctx, "ses:SendEmail", target); err != nil {
		return aws.SendOutcome{Kind: aws.Rejected, Code: "AccessDeniedException", Message: err.Error()}
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if refusal, refused := f.tenantRefusal(target, email); refused {
		return refusal
	}

	var first string
	if len(email.To) > 0 {
		first = email.To[0]
	}
	switch {
	case strings.Contains(first, "+timeout"):
		return aws.SendOutcome{Kind: aws.TimedOut}
	case strings.Contains(first, "+throttle"):
		return aws.SendOutcome{Kind: aws.Throttled}
	case strings.Contains(first, "+error"):
		return aws.SendOutcome{Kind: aws.ServerError, Message: "Service unavailable"}
	case strings.Contains(first, "+noid"):
		return aws.SendOutcome{Kind: aws.AcceptedWithoutID}
	case strings.Contains(first, "+reject"):
		return aws.SendOutcome{Kind: aws.Rejected, Code: "MessageRejected", Message: "Email address is not verified."}
	}

	now := date.Now(ctx)
	messageID := "fake-" + str.UUID7()
	queue := append(f.queues[target.Region], notification(now, target, email, messageID, "Send", nil))
	for _, recipient := range email.Recipients() {
		eventType, detail := outcomeFor(now, recipient)
		queue = append(queue, notification(now, target, email, messageID, eventType, detail))

		// Tenants keep their own suppression list, so their bounces stay off the account-level one.
		if reason := suppressionReason[eventType]; reason != "" && email.Tenant == "" {
			f.accountSuppressions[target.Region] = append(f.accountSuppressions[target.Region], aws.AccountSuppression{Email: recipient, Reason: reason})
		}
	}
	f.queues[target.Region] = queue
	f.sent = append(f.sent, email)

	return aws.SendOutcome{Kind: aws.Accepted, MessageID: messageID}
}

var suppressionReason = map[string]string{"Bounce": "BOUNCE", "Complaint": "COMPLAINT"}

// tenantRefusal mirrors SES: a tenant send needs the tenant enabled and its configuration set and identity associated.
func (f *AWS) tenantRefusal(target aws.Target, email aws.OutgoingEmail) (aws.SendOutcome, bool) {
	if email.Tenant == "" {
		return aws.SendOutcome{}, false
	}

	tenant, ok := f.tenants[tenantARN(target.Region, email.Tenant)]
	switch {
	case !ok:
		return badRequest("Tenant %s does not exist.", email.Tenant), true
	case !tenant.status.Sending():
		return aws.SendOutcome{
			Kind:    aws.Rejected,
			Code:    "SendingPausedException",
			Message: fmt.Sprintf("Sending is paused for tenant %s.", email.Tenant),
		}, true
	}

	from := email.From
	if _, address, ok := strings.Cut(from, "<"); ok {
		from = strings.TrimSuffix(address, ">")
	}
	identityAssociated := false
	for _, name := range []string{from, dns.DomainOf(from)} {
		identityAssociated = identityAssociated ||
			slices.Contains(tenant.associations, aws.TenantResource{Kind: aws.IdentityResource, Name: strings.ToLower(name)})
	}
	setAssociated := slices.Contains(tenant.associations, aws.TenantResource{Kind: aws.ConfigurationSet, Name: email.ConfigurationSet})
	if !identityAssociated || !setAssociated {
		return badRequest("The identity or configuration set isn't associated with tenant %s.", email.Tenant), true
	}

	return aws.SendOutcome{}, false
}

func badRequest(format string, args ...any) aws.SendOutcome {
	return aws.SendOutcome{Kind: aws.Rejected, Code: "BadRequestException", Message: fmt.Sprintf(format, args...)}
}

func (f *AWS) CreateTopic(ctx context.Context, target aws.Target, name string) (string, error) {
	return fmt.Sprintf("arn:aws:sns:%s:%s:%s", target.Region, AccountID, name), f.call(ctx, "sns:CreateTopic", target)
}

func (f *AWS) CreateQueue(ctx context.Context, target aws.Target, queue aws.QueueSpec) (aws.QueueRef, error) {
	return aws.QueueRef{
		URL: fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/%s", target.Region, AccountID, queue.Name),
		ARN: fmt.Sprintf("arn:aws:sqs:%s:%s:%s", target.Region, AccountID, queue.Name),
	}, f.call(ctx, "sqs:CreateQueue", target)
}

func (f *AWS) Subscribe(ctx context.Context, target aws.Target, topicARN, _ string) (string, error) {
	return topicARN + ":" + str.UUID7(), f.call(ctx, "sns:Subscribe", target)
}

func (f *AWS) Receive(ctx context.Context, target aws.Target, _ string, max int, _ time.Duration) ([]aws.QueueMessage, error) {
	if err := f.call(ctx, "sqs:ReceiveMessage", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := date.Now(ctx)
	for handle, message := range f.inFlight {
		if now.Sub(message.received) >= visibilityTimeout {
			delete(f.inFlight, handle)
			f.queues[message.region] = append(f.queues[message.region], message.message)
		}
	}

	queue := f.queues[target.Region]
	messages := slices.Clone(queue[:min(max, len(queue))])
	f.queues[target.Region] = queue[len(messages):]

	for i := range messages {
		messages[i].ReceiptHandle = str.Random(32)
		f.inFlight[messages[i].ReceiptHandle] = inFlight{region: target.Region, message: messages[i], received: now}
	}

	return messages, nil
}

func (f *AWS) Depth(ctx context.Context, target aws.Target, queueURL string) (int64, error) {
	if err := f.call(ctx, "sqs:GetQueueAttributes", target); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if strings.HasSuffix(queueURL, "-dlq") {
		return 0, nil
	}

	return int64(len(f.queues[target.Region])), nil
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

	var answers []string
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

func tenantARN(region, name string) string {
	return fmt.Sprintf("arn:aws:ses:%s:%s:tenant/%s", region, AccountID, name)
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
