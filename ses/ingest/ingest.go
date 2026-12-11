// Package ingest reads the SES events each wired region publishes to its queue.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/task"
	"uuid"

	"app/aws"
	"app/dns"
	"app/models"
	"app/services"
	"app/webhooks"
)

const (
	wait          = 10 * time.Second
	batch         = 10
	regionsAtOnce = 8
	receiptsKept  = 14 * 24 * time.Hour
)

// RegionHealth is how events flow in from one region of a connected account.
type RegionHealth struct {
	ID           uuid.UUID           `json:"id"`
	Account      *string             `json:"account"`
	AccountID    *string             `json:"account_id"`
	Readable     bool                `json:"readable"`
	Region       string              `json:"region"`
	WiringStatus models.WiringStatus `json:"wiring_status"`
	LastEventAt  *time.Time          `json:"last_event_at"`
	Waiting      *int64              `json:"waiting"`
	DeadLetters  *int64              `json:"dead_letters"`
}

// Health lists every connected region, with what waits in its queue and its dead-letter queue.
func Health(ctx context.Context) ([]RegionHealth, error) {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	connections, err := model.Query[models.AwsConnection]().With("workspace").Get(ctx)
	if err != nil {
		return nil, err
	}

	regions := []RegionHealth{}
	for _, connection := range connections {
		sorted, err := connection.SortedRegions(ctx)
		if err != nil {
			return nil, err
		}
		for _, region := range sorted {
			depth := func(suffix string) *int64 {
				if region.QueueURL == nil {
					return nil
				}
				depth, err := driver.Depth(ctx, region.Target(), *region.QueueURL+suffix)
				if err != nil {
					return nil
				}
				return &depth
			}
			health := RegionHealth{
				ID:           region.ID,
				AccountID:    connection.AccountID,
				Readable:     connection.Status != models.ConnectionDegraded,
				Region:       region.Region,
				WiringStatus: region.WiringStatus,
				LastEventAt:  region.LastEventAt,
				Waiting:      depth(""),
				DeadLetters:  depth("-dlq"),
			}
			if connection.Workspace != nil {
				health.Account = &connection.Workspace.Name
			}
			regions = append(regions, health)
		}
	}

	return regions, nil
}

// Poll is the ses.ingest tick: it reads SES events from every wired region's queue.
func Poll(ctx context.Context) error {
	regions, err := model.Query[models.ConnectionRegion]().
		WhereEq("wiring_status", models.WiringReady).
		WhereNotNull("queue_url").
		Get(ctx)
	if err != nil {
		return err
	}

	// A region that fails is reported and skipped, so one broken account never holds up everyone else's events.
	return task.Each(ctx, regions, regionsAtOnce, func(ctx context.Context, region models.ConnectionRegion) error {
		_, err := cache.Lock("ingest:"+region.ID.String(), time.Minute).Run(ctx, func(ctx context.Context) error {
			return pollRegion(ctx, &region)
		})
		if err != nil {
			laravel.Report(ctx, fmt.Errorf("read SES events in %s for connection %s: %w", region.Region, region.AwsConnectionID, err))
		}

		return nil
	})
}

func pollRegion(ctx context.Context, region *models.ConnectionRegion) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	messages, err := driver.Receive(ctx, region.Target(), *region.QueueURL, batch, wait)
	if denied, ok := errors.AsType[*aws.AccessDenied](err); ok {
		return models.DegradeConnection(ctx, region.AwsConnectionID, models.CantReadEvents(region.Region), denied.Error())
	} else if err != nil {
		return err
	}
	if err := models.RestoreConnection(ctx, region.AwsConnectionID, models.CantReadEvents(region.Region)); err != nil {
		return err
	}

	// A message that fails stays in the queue: SQS redelivers it, and moves it to the dead-letter queue in the end.
	var handled []string
	for _, message := range messages {
		if err := Ingest(ctx, region, message); err != nil {
			laravel.Report(ctx, fmt.Errorf("store SES event %s from %s: %w", message.MessageID, region.Region, err))
			continue
		}
		handled = append(handled, message.ReceiptHandle)
	}
	if len(handled) == 0 {
		return nil
	}

	return driver.Delete(ctx, region.Target(), *region.QueueURL, handled)
}

// Ingest stores one SQS message, in one transaction: a duplicate SNS delivery is a no-op.
func Ingest(ctx context.Context, region *models.ConnectionRegion, message aws.QueueMessage) error {
	var envelope struct {
		MessageID string
		TopicArn  string
		Message   string
	}
	var event map[string]any
	if json.Unmarshal([]byte(message.Body), &envelope) != nil || json.Unmarshal([]byte(envelope.Message), &event) != nil ||
		envelope.MessageID == "" {
		return dropOne(ctx, "malformed")
	}
	if region.TopicARN == nil || *region.TopicARN != envelope.TopicArn {
		return dropOne(ctx, "unregistered_source")
	}
	kind, ok := models.EventTypeFromSes(text(event, "eventType"))
	if !ok {
		return dropOne(ctx, "malformed")
	}
	stream, ok := registered(region, text(event, "mail", "tags", "ses:configuration-set", "0"))
	if !ok {
		return dropOne(ctx, "unregistered_config_set")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		inserted, err := db.Exec(ctx, `
			insert into inbound_receipts (sns_message_id, connection_region_id, received_at) values (?, ?, ?)
			on conflict do nothing`,
			envelope.MessageID, region.ID, date.Now(ctx))
		if err != nil {
			return err
		}
		if rows, err := inserted.RowsAffected(); err != nil || rows == 0 {
			return err
		}

		sesMessageID := text(event, "mail", "messageId")
		message, err := attributed(ctx, region, event, sesMessageID)
		if err != nil {
			return err
		}
		recipient, err := campaignRecipient(ctx, region, event)
		if err != nil {
			return err
		}
		// A transactional config set event with no Sesame message was sent straight through SES.
		if stream == models.TransactionalStream && message == nil {
			stream = models.ExternalStream
		}
		occurredAt := occurredAt(ctx, event, kind)
		workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(sanitised(event))
		if err != nil {
			return err
		}

		for _, address := range recipients(event, kind) {
			stored := models.EmailEvent{
				WorkspaceID:  workspace.ID,
				Region:       region.Region,
				Stream:       stream,
				EventType:    kind,
				Subtype:      optional(subtype(event, kind)),
				Recipient:    address,
				SesMessageID: sesMessageID,
				Detail:       optional(detail(event, kind)),
				Payload:      db.JSON[json.RawMessage]{V: payload},
				OccurredAt:   occurredAt,
				ReceivedAt:   date.Now(ctx),
			}
			if message != nil {
				stored.MessageID, stored.ClientRef = &message.ID, message.ClientRef
			}
			if recipient != nil {
				stored.CampaignID, stored.CampaignRecipientID = &recipient.CampaignID, &recipient.ID
			}
			if err := model.Create(ctx, &stored); err != nil {
				return err
			}
			if err := webhooks.Notify(ctx, &workspace, string(kind), &stored.ID, stored.WebhookData()); err != nil {
				return err
			}
			if err := count(ctx, region, kind); err != nil {
				return err
			}
			if err := suppress(ctx, &stored, event); err != nil {
				return err
			}
		}
		if recipient != nil {
			if err := settleRecipient(ctx, recipient, sesMessageID); err != nil {
				return err
			}
		}

		if message != nil {
			values := db.Values{"last_event": string(kind), "last_event_at": occurredAt}
			if message.State == models.Uncertain {
				// Any event is proof SES took the email.
				values["state"], values["ses_message_id"] = models.Accepted, sesMessageID
			}
			if err := model.Update(ctx, message, values); err != nil {
				return err
			}
		}

		return model.Update(ctx, region, db.Values{"last_event_at": date.Now(ctx)})
	})
}

// registered tells the stream of an event from the region's own configuration sets, never from the payload.
func registered(region *models.ConnectionRegion, configurationSet string) (models.Stream, bool) {
	switch {
	case region.ConfigSet != nil && *region.ConfigSet == configurationSet:
		return models.TransactionalStream, true
	case region.MktgConfigSet != nil && *region.MktgConfigSet == configurationSet:
		return models.MarketingStream, true
	}

	return "", false
}

func attributed(ctx context.Context, region *models.ConnectionRegion, event map[string]any, sesMessageID string) (*models.Message, error) {
	query := model.Query[models.Message]().WhereEq("workspace_id", region.WorkspaceID)
	if id, err := uuid.Parse(text(event, "mail", "tags", "sesame_message_id", "0")); err == nil {
		query = query.WhereEq("id", id)
	} else {
		query = query.WhereEq("ses_message_id", sesMessageID)
	}

	message, err := query.First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &message, err
}

func campaignRecipient(ctx context.Context, region *models.ConnectionRegion, event map[string]any) (*models.CampaignRecipient, error) {
	id, err := uuid.Parse(text(event, "mail", "tags", "sesame_recipient", "0"))
	if err != nil {
		return nil, nil
	}
	recipient, err := model.Query[models.CampaignRecipient]().WhereEq("id", id).WhereEq("workspace_id", region.WorkspaceID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &recipient, err
}

// settleRecipient treats any event as proof SES took the email, which settles a send nobody could be sure about.
func settleRecipient(ctx context.Context, recipient *models.CampaignRecipient, sesMessageID string) error {
	if recipient.Status != models.RecipientUncertain && recipient.Status != models.RecipientSending {
		return nil
	}
	err := model.Update(ctx, recipient, db.Values{"status": models.RecipientSent, "ses_message_id": sesMessageID, "sent_at": date.Now(ctx)})
	if err != nil {
		return err
	}

	return models.FinishCampaignIfDone(ctx, recipient.CampaignID)
}

// sections names the object SES puts an event type's details in, such as bounce for a Bounce.
var sections = map[models.EventType]string{
	models.BounceEvent:        "bounce",
	models.ComplaintEvent:     "complaint",
	models.DeliveryEvent:      "delivery",
	models.DeliveryDelayEvent: "deliveryDelay",
	models.OpenEvent:          "open",
	models.ClickEvent:         "click",
	models.RejectEvent:        "reject",
}

func recipients(event map[string]any, kind models.EventType) []string {
	list := map[models.EventType][]string{
		models.BounceEvent:        {"bounce", "bouncedRecipients"},
		models.ComplaintEvent:     {"complaint", "complainedRecipients"},
		models.DeliveryDelayEvent: {"deliveryDelay", "delayedRecipients"},
		models.DeliveryEvent:      {"delivery", "recipients"},
	}[kind]
	if list == nil {
		list = []string{"mail", "destination"}
	}

	items, _ := get(event, list...).([]any)
	var addresses []string
	for _, item := range items {
		address, ok := item.(string)
		if !ok {
			address = text(item, "emailAddress")
		}
		if address != "" {
			addresses = append(addresses, strings.ToLower(address))
		}
	}

	return addresses
}

func occurredAt(ctx context.Context, event map[string]any, kind models.EventType) time.Time {
	for _, timestamp := range []string{text(event, sections[kind], "timestamp"), text(event, "mail", "timestamp")} {
		if at, err := time.Parse(time.RFC3339, timestamp); err == nil {
			return at
		}
	}

	return date.Now(ctx)
}

func subtype(event map[string]any, kind models.EventType) string {
	switch kind {
	case models.BounceEvent:
		return text(event, "bounce", "bounceType")
	case models.ComplaintEvent:
		return text(event, "complaint", "complaintFeedbackType")
	case models.DeliveryDelayEvent:
		return text(event, "deliveryDelay", "delayType")
	}

	return ""
}

// detail is a one-line summary, such as `Permanent · General · 550 5.1.1 user unknown`.
func detail(event map[string]any, kind models.EventType) string {
	fields := map[models.EventType][]string{
		models.DeliveryEvent:      {"smtpResponse", "reportingMTA"},
		models.BounceEvent:        {"bounceType", "bounceSubType", "bouncedRecipients.0.diagnosticCode"},
		models.ComplaintEvent:     {"complaintSubType", "complaintFeedbackType"},
		models.DeliveryDelayEvent: {"delayType", "delayedRecipients.0.status"},
		models.OpenEvent:          {"userAgent"},
		models.ClickEvent:         {"link"},
		models.RejectEvent:        {"reason"},
	}[kind]

	var parts []string
	for _, field := range fields {
		if part := text(event, append([]string{sections[kind]}, strings.Split(field, ".")...)...); part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " · ")
}

// sanitised keeps what helps explain a delivery and drops what identifies people beyond the recipient: headers and IPs.
func sanitised(event map[string]any) map[string]any {
	if mail, ok := event["mail"].(map[string]any); ok {
		delete(mail, "headers")
		delete(mail, "commonHeaders")
		delete(mail, "headersTruncated")
		if tags, ok := mail["tags"].(map[string]any); ok {
			for name := range tags {
				if strings.HasPrefix(name, "ses:") || strings.HasPrefix(name, "sesame_") {
					delete(tags, name)
				}
			}
		}
	}
	stripIPAddresses(event)

	return event
}

func stripIPAddresses(value any) {
	switch value := value.(type) {
	case map[string]any:
		delete(value, "ipAddress")
		for _, child := range value {
			stripIPAddresses(child)
		}
	case []any:
		for _, item := range value {
			stripIPAddresses(item)
		}
	}
}

// suppress stops all further mail to an address after a permanent bounce or a complaint, and marks the contact.
func suppress(ctx context.Context, stored *models.EmailEvent, event map[string]any) error {
	var reason models.SuppressionReason
	var status models.ContactStatus
	var detail string
	switch {
	case stored.EventType == models.BounceEvent && text(event, "bounce", "bounceType") == "Permanent":
		reason, status, detail = models.Bounced, models.ContactBounced, bounceReason(text(event, "bounce", "bounceSubType"))
	case stored.EventType == models.ComplaintEvent:
		reason, status, detail = models.Complained, models.ContactComplained, "Marked as spam"
	default:
		return nil
	}
	if dns.DomainOf(stored.Recipient) == models.SimulatorDomain {
		return nil
	}

	origin := models.Origin{Detail: &detail, EmailEventID: &stored.ID}
	if err := models.Suppress(ctx, stored.WorkspaceID, stored.Recipient, reason, "ses", origin); err != nil {
		return err
	}
	_, err := model.Query[models.Contact]().WhereEq("workspace_id", stored.WorkspaceID).WhereEq("email", stored.Recipient).Update(ctx, db.Values{"status": status})

	return err
}

func bounceReason(subtype string) string {
	switch subtype {
	case "NoEmail":
		return "Mailbox doesn’t exist"
	case "Suppressed", "OnAccountSuppressionList":
		return "On the SES suppression list"
	case "MailboxFull":
		return "Mailbox full"
	case "MessageTooLarge":
		return "Message too large"
	case "ContentRejected", "AttachmentRejected":
		return "Content rejected"
	}

	return "Address refused by the receiving server"
}

var metrics = map[models.EventType]string{
	models.SendEvent:      "sent",
	models.DeliveryEvent:  "delivered",
	models.BounceEvent:    "bounced",
	models.ComplaintEvent: "complained",
	models.OpenEvent:      "opened",
	models.ClickEvent:     "clicked",
	models.RejectEvent:    "rejected",
}

func count(ctx context.Context, region *models.ConnectionRegion, kind models.EventType) error {
	metric, ok := metrics[kind]
	if !ok {
		return nil
	}

	_, err := db.Exec(ctx, `
		insert into usage_daily (workspace_id, region, day, metric, count) values (?, ?, ?, ?, 1)
		on conflict (workspace_id, region, day, metric) do update set count = usage_daily.count + 1`,
		region.WorkspaceID, region.Region, date.Of(date.Now(ctx)), metric)

	return err
}

func dropOne(ctx context.Context, reason string) error {
	_, err := db.Exec(ctx, `
		insert into ingest_drops (day, reason, count) values (?, ?, 1)
		on conflict (day, reason) do update set count = ingest_drops.count + 1`,
		date.Of(date.Now(ctx)), reason)

	return err
}

// Prune keeps events for events.retention_days, and SNS ids only as long as SNS might redeliver.
func Prune(ctx context.Context) error {
	days, err := models.Policy[int](ctx, "events.retention_days")
	if err != nil {
		return err
	}
	now := date.Now(ctx)

	if _, err := model.Query[models.EmailEvent]().Where("occurred_at", "<", now.AddDate(0, 0, -days)).Delete(ctx); err != nil {
		return err
	}
	_, err = model.Query[models.InboundReceipt]().Where("received_at", "<", now.Add(-receiptsKept)).Delete(ctx)

	return err
}

// get walks a decoded JSON value: keys index objects, and numbers index arrays.
func get(value any, path ...string) any {
	for _, key := range path {
		switch node := value.(type) {
		case map[string]any:
			value = node[key]
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(node) {
				return nil
			}
			value = node[i]
		default:
			return nil
		}
	}

	return value
}

func text(value any, path ...string) string {
	s, _ := get(value, path...).(string)

	return s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}
