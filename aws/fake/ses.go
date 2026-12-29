package fake

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/str"

	"app/aws"
)

type identity struct {
	created          time.Time
	configurationSet string
	mailFromDomain   string
}

// published stands in for the customer publishing the records and SES seeing them. Names with "fail" fail, and
// names with "pending" never get their records.
func (i *identity) published(now time.Time, name string) bool {
	return !strings.Contains(name, "fail") && !strings.Contains(name, "pending") && now.Sub(i.created) >= verificationDelay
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

func (f *AWS) Account(ctx context.Context, target aws.Target) (aws.SesAccount, error) {
	if err := f.call(ctx, "ses:GetAccount", target); err != nil {
		return aws.SesAccount{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.disabledRegions[target.Region] {
		return aws.SesAccount{}, fmt.Errorf("ses:GetAccount: %w", aws.ErrRegionDisabled)
	}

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
	if review, ok := f.reviews[target.Region]; ok {
		if review.status(now) == aws.ReviewPending {
			return nil
		}
		if review.denied {
			return aws.ErrReviewClosed
		}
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
	for k := range f.identities {
		if k.region == target.Region {
			found := f.identity(now, target, k.name)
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

// DnsSetup stands in for Domain Connect: domains with "cloudflare" or "godaddy" in their name are hosted there,
// and every other provider is unsupported.
func (f *AWS) DnsSetup(ctx context.Context, target aws.Target, name string) (aws.DnsSetup, error) {
	if err := f.call(ctx, "ses:CreateDnsSetupUrl", target); err != nil {
		return aws.DnsSetup{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	name = strings.ToLower(name)
	if _, ok := f.identities[key{target.Region, name}]; !ok {
		return aws.DnsSetup{}, fmt.Errorf("NotFoundException: %s", name)
	}
	for _, provider := range []string{"Cloudflare", "GoDaddy"} {
		if strings.Contains(name, strings.ToLower(provider)) {
			return aws.DnsSetup{Provider: provider, URL: "https://example.com/domain-connect/" + strings.ToLower(provider) + "?domain=" + name}, nil
		}
	}

	return aws.DnsSetup{}, aws.ErrDnsSetupUnsupported
}

func (f *AWS) PutIdentityConfigurationSet(ctx context.Context, target aws.Target, name, configurationSet string) error {
	return f.updateIdentity(ctx, "ses:PutEmailIdentityConfigurationSetAttributes", target, name, func(identity *identity) {
		identity.configurationSet = configurationSet
	})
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
	if err := f.call(ctx, "ses:SendEmail", target); err != nil {
		if _, denied := errors.AsType[*aws.AccessDenied](err); denied {
			return aws.SendOutcome{Kind: aws.Rejected, Code: "AccessDeniedException", Message: err.Error()}, nil
		}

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
	k := key{target.Region, events}
	pending := append(f.notifications[k], notification(now, target, email, messageID, "Send", nil))
	for _, recipient := range email.Recipients() {
		eventType, detail := outcomeFor(now, recipient)
		pending = append(pending, notification(now, target, email, messageID, eventType, detail))
		if strings.Contains(recipient, "+open") {
			pending = append(pending, notification(now, target, email, messageID, "Open", map[string]any{"open": map[string]any{"timestamp": timestampOf(now.Add(time.Minute))}}))
		}

		if reason := suppressionReason[eventType]; reason != "" {
			f.accountSuppressions[target.Region] = append(f.accountSuppressions[target.Region], aws.AccountSuppression{Email: recipient, Reason: reason})
		}
	}
	f.notifications[k] = pending
	f.sent = append(f.sent, email)
	f.sent24h[target.Region] += float64(len(email.Recipients()))

	return aws.SendOutcome{Kind: aws.Accepted, MessageID: messageID}, nil
}

var suppressionReason = map[string]string{"Bounce": "BOUNCE", "Complaint": "COMPLAINT"}

func (f *AWS) identity(now time.Time, target aws.Target, name string) *aws.EmailIdentity {
	stored, ok := f.identities[key{target.Region, name}]
	if !ok {
		return nil
	}

	// "slow" domains have their records in DNS, but SES never gets round to seeing them.
	verified := stored.published(now, name) && !strings.Contains(name, "slow")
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

func sameDestination(a, b aws.EventDestination) bool {
	return a.Name == b.Name && a.TopicARN == b.TopicARN && slices.Equal(a.EventTypes, b.EventTypes)
}

func caseID(region string) string {
	return hashed("case:"+region, 5)
}

func dkimTokens(name string) []string {
	tokens := make([]string, 3)
	for i := range tokens {
		tokens[i] = hashed(fmt.Sprintf("%s:%d", name, i), 16)
	}

	return tokens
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

func notification(now time.Time, target aws.Target, email aws.OutgoingEmail, messageID, eventType string, detail map[string]any) aws.SNSMessage {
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

	return fakeNotification(target.Region, events, timestampOf(now), event)
}
