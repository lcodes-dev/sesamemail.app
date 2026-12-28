package ingest

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"

	"app/aws"
	"app/models"
)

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
	refusal   models.Refusal
}

// parseEvent reads the event out of its SNS notification, or says why it is dropped: only the region's own topic and
// configuration sets are trusted.
func parseEvent(ctx context.Context, region *models.ConnectionRegion, envelope aws.SNSMessage) (sesEvent, string) {
	var body map[string]any
	if envelope.MessageID == "" || json.Unmarshal([]byte(envelope.Message), &body) != nil {
		return sesEvent{}, "malformed"
	}
	if region.TopicARN == nil || *region.TopicARN != envelope.TopicARN {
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
		models.DeliveryDelayEvent: {"delayType", "delayedRecipients.0.status", "delayedRecipients.0.diagnosticCode"},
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

// atOnce is how soon after sending an open or click can only be a scanner that looks at mail before the person does.
const atOnce = 5 * time.Second

// byMachine tells the opens and clicks nobody made: Apple Mail loads every image by itself, under a browser name cut
// down to "Mozilla/5.0", and security scanners go through an email the moment it arrives.
func byMachine(event *sesEvent) bool {
	section := map[models.EventType]string{models.OpenEvent: "open", models.ClickEvent: "click"}[event.kind]
	if section == "" {
		return false
	}
	if event.kind == models.OpenEvent && strings.TrimSpace(jsonString(event.body, section, "userAgent")) == "Mozilla/5.0" {
		return true
	}
	sent, err := time.Parse(time.RFC3339, jsonString(event.body, "mail", "timestamp"))

	return err == nil && !event.occurredAt.Before(sent) && event.occurredAt.Sub(sent) < atOnce
}

// fromDedicatedIP says whether the email left from one of the customer's own IPs, or nil when they have none.
func fromDedicatedIP(region *models.ConnectionRegion, event *sesEvent) *bool {
	ip := jsonString(event.body, "mail", "tags", "ses:outgoing-ip", "0")
	if region.DedicatedIPs == nil || ip == "" {
		return nil
	}

	return new(slices.Contains(region.DedicatedIPs.V, ip))
}

// sanitised keeps what helps explain a delivery and drops what identifies people beyond the recipient: headers, and
// the IP address and user agent of whoever opened or clicked.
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
	stripReaders(event)

	return event
}

func stripReaders(value any) {
	switch value := value.(type) {
	case map[string]any:
		delete(value, "ipAddress")
		delete(value, "userAgent")
		for _, child := range value {
			stripReaders(child)
		}
	case []any:
		for _, item := range value {
			stripReaders(item)
		}
	}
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
