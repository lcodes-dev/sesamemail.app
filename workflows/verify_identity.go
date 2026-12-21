package workflows

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/dns"
	"app/models"
	"app/notifications"
	"app/services"
)

var (
	errDeletedInSES = errors.New("the identity was deleted in SES; delete it here and add it again")
	errDkimFailed   = errors.New("SES couldn't find the DNS records; check them at your DNS provider and run the check again")
	errTooLate      = errors.New("the DNS records weren't found in time; check them at your DNS provider and run the check again")
)

// VerifyIdentity creates an identity in SES, then checks DNS and SES with a growing backoff until SES verifies
// it or its deadline passes.
type VerifyIdentity struct {
	IdentityID uuid.UUID `json:"identity_id"`
}

// CheckNow is "Check DNS now": a value sent to it makes the run check at once instead of finishing its wait.
func CheckNow(identityID uuid.UUID) workflow.Token[struct{}] {
	return workflow.Token[struct{}]("identity." + identityID.String() + ".checks")
}

func (VerifyIdentity) WorkflowName() string { return "identity.verify" }

func (v VerifyIdentity) Key() string { return "identity.verify." + v.IdentityID.String() }

func (v VerifyIdentity) Handle(run *workflow.Run) error {
	throttled := workflow.Tries(aws.ThrottledStepTries)

	if err := run.Do("create identity", v.createIdentity, throttled); err != nil {
		return err
	}
	if err := run.Do("set mail from", v.setMailFrom, throttled); err != nil {
		return err
	}
	if err := run.Do("find dns provider", v.findDnsProvider); err != nil {
		return err
	}

	checks := run.Inbox(CheckNow(v.IdentityID))
	// Asking to check, or connecting the DNS provider, means the records are likely on their way, so the quick
	// checks start over.
	pace := 0
	for attempt := 0; ; attempt++ {
		delay := checkPace(pace)
		done, err := run.Step(fmt.Sprintf("check %d", attempt), v.check(attempt, delay), throttled)
		if err != nil || done {
			return err
		}
		_, asked, err := checks.NextWithin(delay)
		if err != nil {
			return err
		}
		if asked {
			pace = 0
		} else {
			pace++
		}
	}
}

func (v VerifyIdentity) Failed(ctx context.Context, err error) error {
	identity, findErr := model.Find[models.Identity](ctx, v.IdentityID)
	if findErr != nil {
		return ignoreNotFound(findErr)
	}

	return failVerification(ctx, &identity, failureMessage(err))
}

func failVerification(ctx context.Context, identity *models.Identity, reason string) error {
	workspace, err := model.Find[models.Workspace](ctx, identity.WorkspaceID)
	if err != nil {
		return err
	}
	page, err := urls.Route(ctx, "identities.show", "workspace", workspace.Slug, "identity", identity.ID.String())
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, identity, db.Values{
			"status":        models.IdentityFailed,
			"last_error":    reason,
			"next_check_at": nil,
		}); err != nil {
			return err
		}

		return notifications.TellOwners(ctx, &workspace, notifications.IdentityVerificationFailed{
			Workspace: workspace.Name, Identity: identity.Name, Reason: reason, URL: page,
		})
	})
}

func (v VerifyIdentity) createIdentity(ctx context.Context) error {
	identity, ses, err := v.load(ctx)
	if err != nil || identity == nil {
		return err
	}
	region, err := model.Find[models.ConnectionRegion](ctx, identity.ConnectionRegionID)
	if err != nil {
		return err
	}
	if region.ConfigSet == nil {
		return workflow.Fatal(fmt.Errorf("%s isn't wired yet", identity.Region))
	}
	configurationSet := *region.ConfigSet
	target := identity.Target()
	if identity.Imported {
		return importIdentity(ctx, identity, ses)
	}

	created, err := ses.CreateEmailIdentity(ctx, target, identity.Name, configurationSet)
	if err != nil {
		return stepError(err)
	}
	// Deleted while SES was creating it: the delete may have landed first, so undo the create.
	if _, err := model.Find[models.Identity](ctx, identity.ID); db.IsNotFound(err) {
		return stepError(ses.DeleteEmailIdentity(ctx, target, identity.Name))
	}
	if created.ConfigurationSet != configurationSet {
		if err := ses.PutIdentityConfigurationSet(ctx, target, identity.Name, configurationSet); err != nil {
			return stepError(err)
		}
	}

	if identity.Kind == models.DomainIdentity {
		records := dns.Expected
		if identity.Receiving {
			records = dns.ForReceiving
		}
		expected := records(identity.Name, identity.Region, created.DkimTokens, created.DkimZone)
		if err := replaceRecords(ctx, identity, expected); err != nil {
			return err
		}
	}

	connection, err := model.Find[models.AwsConnection](ctx, identity.AwsConnectionID)
	if err != nil {
		return err
	}

	return model.Update(ctx, identity, db.Values{
		"status":      models.IdentityVerifying,
		"account_id":  connection.AccountID,
		"dkim_status": created.DkimStatus,
	})
}

// importIdentity leaves an identity that was already in SES as its owner set it up: Sesame only reads its status,
// and sends name the configuration set themselves.
func importIdentity(ctx context.Context, identity *models.Identity, ses aws.Driver) error {
	found, err := ses.EmailIdentity(ctx, identity.Target(), identity.Name)
	switch {
	case err != nil:
		return stepError(err)
	case found == nil:
		return workflow.Fatal(errDeletedInSES)
	}
	connection, err := model.Find[models.AwsConnection](ctx, identity.AwsConnectionID)
	if err != nil {
		return err
	}
	values := db.Values{"status": models.IdentityVerifying, "account_id": connection.AccountID, "dkim_status": found.DkimStatus}
	if found.MailFromDomain != "" {
		values["mail_from_domain"] = found.MailFromDomain
	}

	return model.Update(ctx, identity, values)
}

func replaceRecords(ctx context.Context, identity *models.Identity, expected []dns.Record) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Related[models.DnsRecord](identity, "dns_records").Delete(ctx); err != nil {
			return err
		}
		records := make([]models.DnsRecord, len(expected))
		for i, record := range expected {
			records[i] = models.NewDnsRecord(identity.ID, record)
		}

		return model.CreateMany(ctx, records)
	})
}

func (v VerifyIdentity) setMailFrom(ctx context.Context) error {
	identity, ses, err := v.load(ctx)
	if err != nil || identity == nil || identity.Kind != models.DomainIdentity || identity.Imported || identity.Receiving {
		return err
	}
	mailFrom := dns.MailFrom(identity.Name)

	if err := ses.PutMailFrom(ctx, identity.Target(), identity.Name, mailFrom); err != nil {
		return stepError(err)
	}

	return model.Update(ctx, identity, db.Values{"mail_from_domain": mailFrom})
}

func (v VerifyIdentity) findDnsProvider(ctx context.Context) error {
	identity, ses, err := v.load(ctx)
	if err != nil || identity == nil {
		return err
	}

	return FindDnsProvider(ctx, identity, ses)
}

// FindDnsProvider notes whether the domain's DNS host can publish the records once its owner approves. Any AWS error
// leaves the records to the owner, as before, so it only returns database errors.
func FindDnsProvider(ctx context.Context, identity *models.Identity, ses aws.Driver) error {
	if identity.Kind != models.DomainIdentity || identity.Imported || identity.Receiving {
		return nil
	}

	setup, err := ses.DnsSetup(ctx, identity.Target(), identity.Name)
	if err != nil || setup.URL == "" {
		return nil
	}

	return model.Update(ctx, identity, db.Values{"dns_provider": setup.Provider})
}

// check reports whether the run is done: SES verified the identity, or it was deleted.
func (v VerifyIdentity) check(attempt int, delay time.Duration) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		identity, ses, err := v.load(ctx)
		if err != nil || identity == nil {
			return true, err
		}
		now := date.Now(ctx)

		dnsReady := true
		if identity.Kind == models.DomainIdentity && !identity.Imported {
			if dnsReady, err = checkRecords(ctx, identity, now); err != nil {
				return false, err
			}
		}
		if !dnsReady {
			due, err := sesPollDue(ctx, identity, now)
			if err != nil {
				return false, err
			}
			if !due {
				return false, wait(ctx, identity, attempt, delay, now)
			}
		}

		found, err := ses.EmailIdentity(ctx, identity.Target(), identity.Name)
		switch {
		case err != nil:
			return false, stepError(err)
		case found == nil:
			return false, workflow.Fatal(errDeletedInSES)
		case found.DkimStatus == aws.DkimFailed:
			return false, workflow.Fatal(errDkimFailed)
		}

		values := db.Values{
			"dkim_status":      found.DkimStatus,
			"mail_from_status": nil,
			"ses_checked_at":   now,
			"next_check_at":    nil,
		}
		if found.MailFromStatus != "" {
			values["mail_from_status"] = found.MailFromStatus
		}
		if found.Verified {
			values["status"], values["verified_at"] = models.IdentityVerified, now
		}
		if err := model.Update(ctx, identity, values); err != nil || found.Verified {
			return found.Verified, err
		}

		return false, wait(ctx, identity, attempt, delay, now)
	}
}

// checkRecords looks each record up and reports whether DNS is ready for SES to verify the identity.
func checkRecords(ctx context.Context, identity *models.Identity, now time.Time) (bool, error) {
	records, err := model.Related[models.DnsRecord](identity, "dns_records").Get(ctx)
	if err != nil {
		return false, err
	}

	ready := true
	for _, record := range records {
		// A resolver hiccup on the customer's side is a miss, not a reason to fail verification.
		answers, _ := services.From(ctx).DNS.Lookup(ctx, record.RecordType, record.Host)
		satisfied := record.Expected().SatisfiedBy(answers)
		// DKIM decides verification; the rest improve deliverability but SES verifies without them.
		ready = ready && (satisfied || record.Purpose != dns.Dkim)

		status := models.RecordPending
		if satisfied {
			status = models.RecordVerified
		}
		if err := model.Update(ctx, &record, db.Values{"status": status, "checked_at": now}); err != nil {
			return false, err
		}
	}
	switch {
	case !ready && identity.DnsFoundAt != nil:
		err = model.Update(ctx, identity, db.Values{"dns_found_at": nil})
	case ready && identity.DnsFoundAt == nil && len(records) > 0:
		err = model.Update(ctx, identity, db.Values{"dns_found_at": now})
	}

	return ready, err
}

// sesPollDue says whether to ask SES even though DNS doesn't look right yet: the customer's resolver may lag.
func sesPollDue(ctx context.Context, identity *models.Identity, now time.Time) (bool, error) {
	if identity.SesCheckedAt == nil {
		return true, nil
	}
	hours, err := models.Policy[int](ctx, models.PolicyIdentitySESPollHours)

	return now.Sub(*identity.SesCheckedAt) >= time.Duration(hours)*time.Hour, err
}

// quickChecks is how many 30 second checks come first: people usually publish records within minutes of adding a
// domain, so Sesame looks often at first and backs off later.
const quickChecks = 60

func checkPace(attempt int) time.Duration {
	if attempt < quickChecks {
		return 30 * time.Second
	}

	return backoff(attempt - quickChecks)
}

// wait records the next check, or fails the run once the deadline has passed.
func wait(ctx context.Context, identity *models.Identity, attempt int, delay time.Duration, now time.Time) error {
	if !now.Before(identity.VerifyDeadlineAt) {
		return workflow.Fatal(errTooLate)
	}

	return model.Update(ctx, identity, db.Values{
		"check_attempts": attempt + 1,
		"next_check_at":  now.Add(delay),
	})
}

// load is the identity, or nil once it's been deleted: deleting an identity ends its run.
func (v VerifyIdentity) load(ctx context.Context) (*models.Identity, aws.Driver, error) {
	identity, err := model.Find[models.Identity](ctx, v.IdentityID)
	if db.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	driver, err := services.From(ctx).AWS()

	return &identity, driver, err
}
