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
	"app/notifications"
	"app/services"
	"app/webhooks"
)

const (
	// regionsAtOnce is high because each region's poll is one idle long-poll request.
	regionsAtOnce = 256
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

	err = aws.Drain(ctx, driver, region.Target(), *region.QueueURL, func(ctx context.Context, message aws.QueueMessage) error {
		return Ingest(ctx, region, message)
	})
	if denied, ok := errors.AsType[*aws.AccessDenied](err); ok {
		return notifications.DegradeConnection(ctx, region.AwsConnectionID, models.CantReadEvents(region.Region), denied.Error())
	} else if err != nil {
		return err
	}

	return models.RestoreConnection(ctx, region.AwsConnectionID, models.CantReadEvents(region.Region))
}

// Ingest stores one SQS message, in one transaction: a duplicate SNS delivery is a no-op.
func Ingest(ctx context.Context, region *models.ConnectionRegion, message aws.QueueMessage) error {
	event, dropReason := parseEvent(ctx, region, message)
	if dropReason != "" {
		return models.CountDrop(ctx, dropReason)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if first, err := models.FirstReceipt(ctx, event.snsMessageID, region.ID); err != nil || !first {
			return err
		}
		if err := attributeEvent(ctx, region, &event); err != nil {
			return err
		}
		if err := storeEventPerRecipient(ctx, region, &event); err != nil {
			return err
		}
		if err := settleWhatTheEventProves(ctx, &event); err != nil {
			return err
		}

		return model.Update(ctx, region, db.Values{"last_event_at": date.Now(ctx)})
	})
}

// sesEvent is one SES event as Sesame reads it from its SNS envelope, with what it belongs to once attributed.
type sesEvent struct {
	snsMessageID string
	sesMessageID string
	kind         models.EventType
	stream       models.Stream
	occurredAt   time.Time
	body         map[string]any

	message   *models.Message
	recipient *models.CampaignRecipient
}

// parseEvent reads the event out of its envelope, or says why it is dropped: only the region's own topic and
// configuration sets are trusted.
func parseEvent(ctx context.Context, region *models.ConnectionRegion, message aws.QueueMessage) (sesEvent, string) {
	var envelope struct {
		MessageID string
		TopicArn  string
		Message   string
	}
	var body map[string]any
	if json.Unmarshal([]byte(message.Body), &envelope) != nil || json.Unmarshal([]byte(envelope.Message), &body) != nil ||
		envelope.MessageID == "" {
		return sesEvent{}, "malformed"
	}
	if region.TopicARN == nil || *region.TopicARN != envelope.TopicArn {
		return sesEvent{}, "unregistered_source"
	}
	kind, ok := models.EventTypeFromSes(jsonString(body, "eventType"))
	if !ok {
		return sesEvent{}, "malformed"
	}
	stream, ok := streamForConfigurationSet(region, jsonString(body, "mail", "tags", "ses:configuration-set", "0"))
	if !ok {
		return sesEvent{}, "unregistered_config_set"
	}

	return sesEvent{
		snsMessageID: envelope.MessageID,
		sesMessageID: jsonString(body, "mail", "messageId"),
		kind:         kind,
		stream:       stream,
		occurredAt:   occurredAt(ctx, body, kind),
		body:         body,
	}, ""
}

// attributeEvent finds the Sesame message and campaign recipient the event is about, if any.
func attributeEvent(ctx context.Context, region *models.ConnectionRegion, event *sesEvent) error {
	message, err := messageForEvent(ctx, region, event.body, event.sesMessageID)
	if err != nil {
		return err
	}
	recipient, err := campaignRecipient(ctx, region, event.body)
	if err != nil {
		return err
	}
	event.message, event.recipient = message, recipient
	// A transactional config set event with no Sesame message was sent straight through SES.
	if event.stream == models.TransactionalStream && message == nil {
		event.stream = models.ExternalStream
	}

	return nil
}

// storeEventPerRecipient stores the event once for each address it names, and for each notifies webhooks, counts
// usage and suppresses the address if it bounced or complained.
func storeEventPerRecipient(ctx context.Context, region *models.ConnectionRegion, event *sesEvent) error {
	workspace, err := model.Find[models.Workspace](ctx, region.WorkspaceID)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(sanitised(event.body))
	if err != nil {
		return err
	}

	for _, address := range recipients(event.body, event.kind) {
		stored := models.EmailEvent{
			WorkspaceID:  workspace.ID,
			Region:       region.Region,
			Stream:       event.stream,
			EventType:    event.kind,
			Subtype:      optional(subtype(event.body, event.kind)),
			Recipient:    address,
			SesMessageID: event.sesMessageID,
			Detail:       optional(detail(event.body, event.kind)),
			Payload:      db.JSON[json.RawMessage]{V: payload},
			OccurredAt:   event.occurredAt,
			ReceivedAt:   date.Now(ctx),
		}
		if event.message != nil {
			stored.MessageID, stored.ClientRef = &event.message.ID, event.message.ClientRef
		}
		if event.recipient != nil {
			stored.CampaignID, stored.CampaignRecipientID = &event.recipient.CampaignID, &event.recipient.ID
		}
		if err := model.Create(ctx, &stored); err != nil {
			return err
		}
		if err := webhooks.Notify(ctx, &workspace, string(event.kind), &stored.ID, stored.WebhookData()); err != nil {
			return err
		}
		if err := countEventUsage(ctx, region, event.kind); err != nil {
			return err
		}
		if err := suppress(ctx, &stored, event.body); err != nil {
			return err
		}
		if err := markEngaged(ctx, &stored, event.recipient); err != nil {
			return err
		}
	}

	return nil
}

// markEngaged remembers that a campaign's recipient opened or clicked, so they aren't taken for someone who stopped
// reading.
func markEngaged(ctx context.Context, stored *models.EmailEvent, recipient *models.CampaignRecipient) error {
	if recipient == nil || stored.EventType != models.OpenEvent && stored.EventType != models.ClickEvent {
		return nil
	}
	_, err := db.Exec(ctx, `
		update contacts set last_engaged_at = greatest(coalesce(last_engaged_at, ?), ?) where id = ?`,
		stored.OccurredAt, stored.OccurredAt, recipient.ContactID)

	return err
}

// settleWhatTheEventProves treats any event as proof SES took the email: an uncertain message or campaign
// recipient becomes sent.
func settleWhatTheEventProves(ctx context.Context, event *sesEvent) error {
	if event.recipient != nil {
		if err := markRecipientSentFromEvent(ctx, event.recipient, event.sesMessageID); err != nil {
			return err
		}
	}
	if event.message == nil {
		return nil
	}
	values := db.Values{"last_event": string(event.kind), "last_event_at": event.occurredAt}
	if event.message.State == models.Uncertain {
		values["state"], values["ses_message_id"] = models.Accepted, event.sesMessageID
	}

	return model.Update(ctx, event.message, values)
}

// streamForConfigurationSet tells the stream of an event from the region's own configuration sets, never from the payload.
func streamForConfigurationSet(region *models.ConnectionRegion, configurationSet string) (models.Stream, bool) {
	switch {
	case region.ConfigSet != nil && *region.ConfigSet == configurationSet:
		return models.TransactionalStream, true
	case region.MktgConfigSet != nil && *region.MktgConfigSet == configurationSet:
		return models.MarketingStream, true
	}

	return "", false
}

func messageForEvent(ctx context.Context, region *models.ConnectionRegion, event map[string]any, sesMessageID string) (*models.Message, error) {
	query := model.Query[models.Message]().WhereEq("workspace_id", region.WorkspaceID)
	if id, err := uuid.Parse(jsonString(event, "mail", "tags", "sesame_message_id", "0")); err == nil {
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
	id, err := uuid.Parse(jsonString(event, "mail", "tags", "sesame_recipient", "0"))
	if err != nil {
		return nil, nil
	}
	recipient, err := model.Query[models.CampaignRecipient]().WhereEq("id", id).WhereEq("workspace_id", region.WorkspaceID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &recipient, err
}

// markRecipientSentFromEvent treats any event as proof SES took the email, which settles a send nobody could be sure about.
func markRecipientSentFromEvent(ctx context.Context, recipient *models.CampaignRecipient, sesMessageID string) error {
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

	items, _ := jsonValueAt(event, list...).([]any)
	var addresses []string
	for _, item := range items {
		address, ok := item.(string)
		if !ok {
			address = jsonString(item, "emailAddress")
		}
		if address != "" {
			addresses = append(addresses, strings.ToLower(address))
		}
	}

	return addresses
}

func occurredAt(ctx context.Context, event map[string]any, kind models.EventType) time.Time {
	for _, timestamp := range []string{jsonString(event, sections[kind], "timestamp"), jsonString(event, "mail", "timestamp")} {
		if at, err := time.Parse(time.RFC3339, timestamp); err == nil {
			return at
		}
	}

	return date.Now(ctx)
}

func subtype(event map[string]any, kind models.EventType) string {
	switch kind {
	case models.BounceEvent:
		return jsonString(event, "bounce", "bounceType")
	case models.ComplaintEvent:
		return jsonString(event, "complaint", "complaintFeedbackType")
	case models.DeliveryDelayEvent:
		return jsonString(event, "deliveryDelay", "delayType")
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
		if part := jsonString(event, append([]string{sections[kind]}, strings.Split(field, ".")...)...); part != "" {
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
	case stored.EventType == models.BounceEvent && jsonString(event, "bounce", "bounceType") == "Permanent":
		reason, status, detail = models.Bounced, models.ContactBounced, bounceReason(jsonString(event, "bounce", "bounceSubType"))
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

var metrics = map[models.EventType]models.UsageMetric{
	models.SendEvent:      models.UsageSent,
	models.DeliveryEvent:  models.UsageDelivered,
	models.BounceEvent:    models.UsageBounced,
	models.ComplaintEvent: models.UsageComplained,
	models.OpenEvent:      models.UsageOpened,
	models.ClickEvent:     models.UsageClicked,
	models.RejectEvent:    models.UsageRejected,
}

func countEventUsage(ctx context.Context, region *models.ConnectionRegion, kind models.EventType) error {
	metric, ok := metrics[kind]
	if !ok {
		return nil
	}

	return models.CountUsage(ctx, region.WorkspaceID, region.Region, metric, 1)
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

// jsonValueAt walks a decoded JSON value: keys index objects, and numbers index arrays.
func jsonValueAt(value any, path ...string) any {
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

func jsonString(value any, path ...string) string {
	s, _ := jsonValueAt(value, path...).(string)

	return s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}
