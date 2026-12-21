package feature_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"
	"go.laravel.com/workflowtest"

	"app/aws"
	"app/database/factories"
	"app/dns"
	"app/models"
	"app/notifications"
	"app/services"
	"app/tests"
	"app/workflows"
)

func pendingIdentity(client *laraveltest.Client, kind models.IdentityKind, name string) models.Identity {
	tests.FastControlPlane(client)
	workspace := client.Create(factories.Workspace)
	region := tests.SendingRegion(client, &workspace, "eu-west-1")

	return tests.Identity(client, &region, kind, name)
}

func recordsOf(client *laraveltest.Client, identity *models.Identity) []models.DnsRecord {
	return must(model.Related[models.DnsRecord](identity, "dns_records").Get(client.Context()))
}

func identityNow(client *laraveltest.Client, identity models.Identity) models.Identity {
	return must(model.Find[models.Identity](client.Context(), identity.ID))
}

func allRecords(records []models.DnsRecord, status models.RecordStatus) bool {
	return !slices.ContainsFunc(records, func(r models.DnsRecord) bool { return r.Status != status })
}

func TestADomainVerifiesOnceItsRecordsArePublished(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")

	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	run.AssertWaitingFor(workflows.CheckNow(domain.ID))

	waiting := identityNow(client, domain)
	if waiting.Status != models.IdentityVerifying || *waiting.MailFromDomain != "mail.acme.io" || waiting.NextCheckAt == nil {
		t.Errorf("identity = %s, %v, next check %v", waiting.Status, waiting.MailFromDomain, waiting.NextCheckAt)
	}
	records := recordsOf(client, &domain)
	var dkim []models.DnsRecord
	for _, record := range records {
		if record.Purpose == dns.Dkim {
			dkim = append(dkim, record)
		}
	}
	if len(records) != 6 || len(dkim) != 3 || !strings.HasSuffix(dkim[0].Value, ".dkim.amazonses.com") || !allRecords(records, models.RecordPending) {
		t.Errorf("records = %+v", records)
	}

	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()

	verified := identityNow(client, domain)
	if verified.Status != models.IdentityVerified || *verified.MailFromStatus != aws.MailFromSuccess || verified.VerifiedAt == nil {
		t.Errorf("identity = %s, %v, verified at %v", verified.Status, verified.MailFromStatus, verified.VerifiedAt)
	}
	if !allRecords(recordsOf(client, &domain), models.RecordVerified) {
		t.Error("a record isn't verified")
	}

	fake := tests.FakeAWS(client)
	if created, set := fake.CallsTo("ses:CreateEmailIdentity"), fake.CallsTo("ses:PutEmailIdentityConfigurationSetAttributes"); created != 1 || set != 0 {
		t.Errorf("calls = %d created, %d configuration sets set; want 1, 0", created, set)
	}
}

func TestSESIsOnlyAskedOnceDNSLooksRight(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")
	token := workflows.CheckNow(domain.ID)
	fake := tests.FakeAWS(client)
	lookups := func(want int) {
		t.Helper()
		if got := fake.CallsTo("ses:GetEmailIdentity"); got != want {
			t.Errorf("GetEmailIdentity calls = %d; want %d", got, want)
		}
	}

	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	lookups(1)

	run.Resume(token, struct{}{}).AssertWaitingFor(token)
	run.Resume(token, struct{}{}).AssertWaitingFor(token)
	lookups(1)

	// The fake DNS publishes the records once the fake identity is 20 s old.
	client.Travel(21 * time.Second)
	run.Resume(token, struct{}{}).AssertCompleted()
	lookups(2)
}

func TestADkimFailureInSESFailsTheIdentityWithTheReason(t *testing.T) {
	client := tests.New(t)
	// The fake never publishes records for names containing "fail".
	domain := pendingIdentity(client, models.DomainIdentity, "fail.acme.io")
	workspace := must(model.Find[models.Workspace](client.Context(), domain.WorkspaceID))
	owner := tests.MemberOf(client, &workspace, models.Owner)
	sent := notificationtest.New(client)

	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID}).AssertFailed()

	sent.AssertSentTo(&owner, func(failed notificationtest.Sent[notifications.IdentityVerificationFailed]) bool {
		return failed.Notification.Identity == "fail.acme.io" && strings.Contains(failed.Notification.Reason, "DNS records")
	})

	failed := identityNow(client, domain)
	if failed.Status != models.IdentityFailed || !strings.Contains(*failed.LastError, "couldn't find the DNS records") {
		t.Errorf("identity = %s, %v", failed.Status, failed.LastError)
	}
}

func TestAnEmailAddressVerifiesWithoutDNS(t *testing.T) {
	client := tests.New(t)
	email := pendingIdentity(client, models.EmailIdentity, "hello@acme.io")

	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: email.ID})
	if records := recordsOf(client, &email); len(records) != 0 {
		t.Errorf("records = %+v; want none", records)
	}
	if calls := tests.FakeAWS(client).CallsTo("ses:PutEmailIdentityMailFromAttributes"); calls != 0 {
		t.Errorf("mail-from calls = %d; want 0", calls)
	}

	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()
	if status := identityNow(client, email).Status; status != models.IdentityVerified {
		t.Errorf("status = %s; want verified", status)
	}
}

func TestAnImportedIdentityIsReadButNeverChanged(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")
	check(model.Update(client.Context(), &domain, db.Values{"imported": true}))
	fake := tests.FakeAWS(client)
	must(fake.CreateEmailIdentity(client.Context(), domain.Target(), "acme.io", ""))

	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()

	for operation, want := range map[string]int{
		"ses:CreateEmailIdentity":                        1,
		"ses:PutEmailIdentityMailFromAttributes":         0,
		"ses:PutEmailIdentityConfigurationSetAttributes": 0,
	} {
		if calls := fake.CallsTo(operation); calls != want {
			t.Errorf("%s calls = %d; want %d", operation, calls, want)
		}
	}
	if records := recordsOf(client, &domain); len(records) != 0 {
		t.Errorf("records = %d; want none", len(records))
	}
	if status := identityNow(client, domain).Status; status != models.IdentityVerified {
		t.Errorf("status = %s; want verified", status)
	}
}

func TestDeletingTheIdentityEndsTheRun(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")
	token := workflows.CheckNow(domain.ID)

	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	check(model.Delete(client.Context(), &domain))

	run.Resume(token, struct{}{}).AssertCompleted()
}

func TestRecordsFromAnEarlierIdentityAreDropped(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")
	check(model.Create(client.Context(), &models.DnsRecord{
		IdentityID: domain.ID,
		Purpose:    dns.Dkim,
		RecordType: dns.CNAME,
		Host:       "stale._domainkey.acme.io",
		Value:      "stale.dkim.amazonses.com",
		Status:     models.RecordPending,
	}))

	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})

	records := recordsOf(client, &domain)
	if len(records) != 6 || slices.ContainsFunc(records, func(r models.DnsRecord) bool { return strings.HasPrefix(r.Host, "stale.") }) {
		t.Errorf("records = %+v", records)
	}
}

type brokenDNS struct{}

func (brokenDNS) Lookup(context.Context, dns.Type, string) ([]string, error) {
	return nil, errors.New("SERVFAIL")
}

func TestResolverErrorsCountAsMissingRecords(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).DNS = brokenDNS{}
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")
	token := workflows.CheckNow(domain.ID)

	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	run.Resume(token, struct{}{}).AssertWaitingFor(token)

	if status := identityNow(client, domain).Status; status != models.IdentityVerifying {
		t.Errorf("status = %s; want verifying", status)
	}
}

func TestDNSIsCheckedEveryThirtySecondsAtFirst(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "acme.io")
	started := date.Now(client.Context())

	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID}).
		AssertWaitingFor(workflows.CheckNow(domain.ID))

	if next := identityNow(client, domain).NextCheckAt; next == nil || next.Sub(started) > 31*time.Second {
		t.Errorf("next check at %v; want within 30 s of %v", next, started)
	}
}

func TestAskingToCheckStartsTheQuickChecksOver(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "pending-acme.io")
	token := workflows.CheckNow(domain.ID)
	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	for range 64 {
		client.Travel(5 * time.Minute)
		run.Advance()
	}
	if next := identityNow(client, domain).NextCheckAt; next == nil || next.Sub(date.Now(client.Context())) <= 31*time.Second {
		t.Fatalf("next check at %v; want the checks to have backed off", next)
	}

	run.Resume(token, struct{}{}).AssertWaitingFor(token)

	if next := identityNow(client, domain).NextCheckAt; next == nil || next.Sub(date.Now(client.Context())) > 31*time.Second {
		t.Errorf("next check at %v; want within 30 s again", next)
	}
}

func TestRecordsSesameSeesBeforeAWSAreNotedAsFound(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "slow-acme.io")
	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	if found := identityNow(client, domain).DnsFoundAt; found != nil {
		t.Fatalf("dns found at %v before the records were published", found)
	}

	client.Travel(31 * time.Second)
	run.Advance().AssertWaitingFor(workflows.CheckNow(domain.ID))

	waiting := identityNow(client, domain)
	if waiting.DnsFoundAt == nil || waiting.Status != models.IdentityVerifying {
		t.Errorf("identity = %s, dns found at %v", waiting.Status, waiting.DnsFoundAt)
	}
}
