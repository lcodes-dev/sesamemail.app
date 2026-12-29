package inbound

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/task"

	"app/aws"
	"app/aws/iam"
	"app/dmarc"
	"app/email"
	"app/models"
	"app/services"
)

const (
	// settleAfter leaves an email that just arrived to its own notification.
	settleAfter = time.Hour
	// recheck looks back past the last check, for emails stored while it ran.
	recheck = 24 * time.Hour
)

// RecoverMissed files the emails SES stored that Sesame never handled: their notification was lost, or an older
// Sesame couldn't read them. No automatic reply goes out, since the customer wrote a while ago.
func RecoverMissed(ctx context.Context) error {
	return eachReceivingRegion(ctx, "couldn't look for missed emails", recoverRegion)
}

// KeepMail has each region's bucket keep received email for as long as the platform's setting says.
func KeepMail(ctx context.Context) error {
	days, err := models.Policy[int](ctx, models.PolicyInboundKeepDays)
	if err != nil {
		return err
	}

	return eachReceivingRegion(ctx, "couldn't set how long received email is kept", func(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion) error {
		if region.InboundKeepDays == nil || int(*region.InboundKeepDays) != days {
			if err := driver.KeepInboundMail(ctx, region.Target(), *region.InboundBucket, days); err != nil {
				return err
			}
			if err := model.Update(ctx, region, db.Values{"inbound_keep_days": days}); err != nil {
				return err
			}
		}
		_, err := db.Table("conversation_messages").
			WhereEq("workspace_id", region.WorkspaceID).
			WhereNotNull("raw_key").
			WhereEq("files_gone", false).
			Where("created_at", "<", date.Now(ctx).AddDate(0, 0, -days)).
			Update(ctx, db.Values{"files_gone": true})

		return err
	})
}

func eachReceivingRegion(ctx context.Context, failure string, do func(context.Context, aws.Driver, *models.ConnectionRegion) error) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	regions, err := model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		With("aws_connection").
		WhereEq("receiving_status", models.WiringReady).
		WhereNotNull("inbound_bucket").
		WhereRelation("aws_connection", "status", "<>", models.ConnectionFailed).
		Get(ctx)
	if err != nil {
		return err
	}

	return task.Each(ctx, regions, 8, func(ctx context.Context, region models.ConnectionRegion) error {
		if err := do(ctx, driver, &region); err != nil {
			slog.WarnContext(ctx, failure, "region", region.ID, "error", err)
		}

		return nil
	})
}

func recoverRegion(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion) error {
	if region.AwsConnection.Lacks(iam.ListsInboundSince) {
		return nil
	}
	now := date.Now(ctx)
	var since time.Time
	if region.InboundCheckedAt != nil {
		since = region.InboundCheckedAt.Add(-recheck)
	}
	stored, err := driver.InboundObjects(ctx, region.Target(), *region.InboundBucket, region.WorkspaceID.String()+"/", since)
	if err != nil {
		return err
	}
	stored = slices.DeleteFunc(stored, func(object aws.StoredObject) bool { return object.StoredAt.After(now.Add(-settleAfter)) })
	slices.SortFunc(stored, func(a, b aws.StoredObject) int { return a.StoredAt.Compare(b.StoredAt) })

	var failures []error
	for chunk := range slices.Chunk(stored, 500) {
		missed, err := unhandled(ctx, chunk)
		if err != nil {
			return err
		}
		for _, object := range missed {
			if err := recoverObject(ctx, driver, region, object); err != nil {
				failures = append(failures, err)
			}
		}
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	if err := model.Update(ctx, region, db.Values{"inbound_checked_at": now.Add(-settleAfter)}); err != nil {
		return err
	}
	_, err = db.Table("inbound_objects").
		WhereEq("connection_region_id", region.ID).
		Where("handled_at", "<", now.Add(-settleAfter-2*recheck)).
		Delete(ctx)

	return err
}

// unhandled leaves out the emails a conversation, held mail or an earlier check already accounts for.
func unhandled(ctx context.Context, stored []aws.StoredObject) ([]aws.StoredObject, error) {
	keys := make([]string, len(stored))
	for i, object := range stored {
		keys[i] = object.Key
	}
	handled := map[string]bool{}
	for table, column := range map[string]string{"conversation_messages": "raw_key", "held_emails": "object_key", "inbound_objects": "object_key"} {
		found, err := db.Table(table).WhereIn(column, keys).Pluck[string](ctx, column)
		if err != nil {
			return nil, err
		}
		for _, key := range found {
			handled[key] = true
		}
	}

	return slices.DeleteFunc(slices.Clone(stored), func(object aws.StoredObject) bool { return handled[object.Key] }), nil
}

func recoverObject(ctx context.Context, driver aws.Driver, region *models.ConnectionRegion, object aws.StoredObject) error {
	raw, err := driver.InboundObject(ctx, region.Target(), *region.InboundBucket, object.Key)
	if errors.Is(err, aws.ErrObjectGone) {
		return nil
	}
	if err != nil {
		return err
	}
	receipt := inboundReceipt{bucket: *region.InboundBucket, key: object.Key}
	if parsed, ok := email.Parse(raw); ok {
		receipt.recipients = recipientsOf(parsed)
		receipt.verdicts = verdictsOf(parsed)
		from, _ := parsed.From()
		if receipt.verdicts.Virus || slices.Contains(forwardConfirmationSenders, from) {
			_, err := models.FirstHandling(ctx, object.Key, region.ID)
			return err
		}
	}
	receipt.recipients, err = existingAt(ctx, region, receipt.recipients, object.StoredAt)
	if err != nil {
		return err
	}
	if len(receipt.recipients) == 0 {
		_, err := models.FirstHandling(ctx, object.Key, region.ID)
		return err
	}
	_, _, err = file(ctx, region, receipt, raw, object.StoredAt)

	return err
}

// existingAt keeps the recipients whose inbox was already there when the email arrived: mail for an inbox deleted
// and added again stays deleted.
func existingAt(ctx context.Context, region *models.ConnectionRegion, recipients []string, at time.Time) ([]string, error) {
	var kept []string
	for _, recipient := range recipients {
		if dmarc.IsReport(recipient) {
			kept = append(kept, recipient)
			continue
		}
		inbox, _, err := inboxForRecipient(ctx, region.WorkspaceID, recipient)
		if err != nil {
			return nil, err
		}
		if inbox != nil && !inbox.CreatedAt.After(at) {
			kept = append(kept, recipient)
		}
	}

	return kept, nil
}

var receivedFor = regexp.MustCompile(`(?i)\sfor\s+<?([^\s<>;]+@[^\s<>;]+)>?`)

// recipientsOf is who the email was for. SES writes the address it received it at in the first Received header; the
// headers the sender wrote are the next best thing.
func recipientsOf(parsed *email.Parsed) []string {
	if received := parsed.Header["Received"]; len(received) > 0 {
		if match := receivedFor.FindStringSubmatch(received[0]); match != nil {
			return []string{strings.ToLower(match[1])}
		}
	}
	var recipients []string
	for _, header := range []string{"Delivered-To", "X-Forwarded-To", "To", "Cc"} {
		recipients = append(recipients, parsed.AddressStrings(header)...)
	}
	slices.Sort(recipients)

	return slices.Compact(recipients)
}

// verdictsOf reads the checks SES ran from the headers it adds in front of the sender's.
func verdictsOf(parsed *email.Parsed) models.Verdicts {
	failed := func(name string) bool { return strings.EqualFold(strings.TrimSpace(parsed.Header.Get(name)), "FAIL") }
	results := strings.ToLower(parsed.Header.Get("Authentication-Results"))

	return models.Verdicts{
		Spam:  failed("X-SES-Spam-Verdict"),
		Virus: failed("X-SES-Virus-Verdict"),
		Spf:   strings.Contains(results, "spf=fail"),
		Dkim:  strings.Contains(results, "dkim=fail"),
		Dmarc: strings.Contains(results, "dmarc=fail"),
	}
}
