// Package ingest handles the SES events each wired region publishes via SNS HTTPS webhooks.
package ingest

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/actions"
	"app/aws"
	"app/campaigns"
	"app/dns"
	"app/mailbox"
	"app/models"
	"app/ses/sending"
)

const receiptsKept = 14 * 24 * time.Hour

// Ingest stores one SNS notification, in one transaction: a duplicate SNS delivery is a no-op.
func Ingest(ctx context.Context, region *models.ConnectionRegion, message aws.SNSMessage) error {
	event, dropReason := parseEvent(ctx, region, message)
	if dropReason != "" {
		return models.CountDrop(ctx, dropReason)
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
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
	if err != nil {
		return err
	}
	if event.refusal == models.RefusedIP && event.recipient != nil && event.message != nil && event.message.IdentityID != nil {
		// Waiting a minute counts the refusals that come in together.
		if _, err := queue.Delay(time.Minute).Dispatch(ctx, campaigns.CheckSender{IdentityID: *event.message.IdentityID}); err != nil {
			return err
		}
	}
	if event.kind == models.BounceEvent || event.kind == models.ComplaintEvent {
		if checkErr := sending.CheckWorkspace(ctx, region.WorkspaceID); checkErr != nil {
			slog.WarnContext(ctx, "couldn't check sending guardrail", "workspace", region.WorkspaceID, "error", checkErr)
		}
	}

	return nil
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

// storeEventPerRecipient stores the event once for each address it names, and for each counts usage and
// suppresses the address if it bounced or complained.
func storeEventPerRecipient(ctx context.Context, region *models.ConnectionRegion, event *sesEvent) error {
	// Reading who opened it has to come before the address and app are dropped.
	machine, dedicated := byMachine(event), fromDedicatedIP(region, event)
	payload, err := json.Marshal(sanitised(event.body))
	if err != nil {
		return err
	}

	for _, address := range recipients(event.body, event.kind) {
		provider, err := mailbox.Of(ctx, dns.DomainOf(address))
		if err != nil {
			return err
		}
		stored := models.EmailEvent{
			WorkspaceID:  region.WorkspaceID,
			Region:       region.Region,
			Stream:       event.stream,
			EventType:    event.kind,
			Subtype:      models.OptionalString(subtype(event.body, event.kind)),
			Recipient:    address,
			SesMessageID: event.sesMessageID,
			Provider:     &provider,
			Machine:      machine,
			Dedicated:    dedicated,
			Detail:       models.OptionalString(detail(event.body, event.kind)),
			Payload:      db.JSON[json.RawMessage]{V: payload},
			OccurredAt:   event.occurredAt,
			ReceivedAt:   date.Now(ctx),
		}
		if stored.Detail != nil && (event.kind == models.BounceEvent || event.kind == models.DeliveryDelayEvent) {
			refusal := mailbox.RefusalIn(*stored.Detail)
			if jsonString(event.body, "bounce", "bounceSubType") == "EmailValidationSuppressed" {
				refusal = models.NeverSent
			}
			if refusal != "" {
				stored.Refusal, event.refusal = &refusal, refusal
			}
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
		if event.refusal == models.NeverSent && event.recipient != nil {
			err := model.Update(ctx, event.recipient, db.Values{"status": models.RecipientSkipped, "last_error": "Amazon’s check says this address would bounce"})
			if err != nil {
				return err
			}
		}
		if err := announce(ctx, &stored, event.contactID()); err != nil {
			return err
		}
		if err := countEventUsage(ctx, region, &stored); err != nil {
			return err
		}
		if err := countSenderDay(ctx, event, provider); err != nil {
			return err
		}
		if err := suppress(ctx, &stored, event.body); err != nil {
			return err
		}
		if err := markEngaged(ctx, &stored, event.contactID()); err != nil {
			return err
		}
	}

	return nil
}

// countSenderDay counts account email toward what its sender sent the provider today. Campaigns count theirs before
// sending, to stay within the day's allowance.
func countSenderDay(ctx context.Context, event *sesEvent, provider models.Provider) error {
	if event.kind != models.SendEvent || event.message == nil || event.message.IdentityID == nil || event.message.Source == models.FromCampaign {
		return nil
	}

	return models.CountSent(ctx, *event.message.IdentityID, provider, 1, 0)
}

// contactID is the contact a campaign or an automation wrote to.
func (e *sesEvent) contactID() *uuid.UUID {
	switch {
	case e.recipient != nil:
		return e.recipient.ContactID
	case e.message != nil:
		return e.message.ContactID
	}

	return nil
}

func announce(ctx context.Context, stored *models.EmailEvent, contactID *uuid.UUID) error {
	activity, ok := stored.Activity(contactID)
	if !ok {
		return nil
	}

	return event.Dispatch(ctx, activity)
}

// markEngaged remembers that a contact opened or clicked, so they aren't taken for someone who stopped
// reading.
func markEngaged(ctx context.Context, stored *models.EmailEvent, contactID *uuid.UUID) error {
	how, engaged := map[models.EventType]models.Engagement{
		models.OpenEvent: models.EngagedOpen, models.ClickEvent: models.EngagedClick,
	}[stored.EventType]
	if contactID == nil || !engaged || stored.Machine {
		return nil
	}

	return models.MarkEngaged(ctx, stored.WorkspaceID, *contactID, how, stored.OccurredAt)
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
	if recipient.ContactID != nil {
		if err := models.MarkCampaignSent(ctx, recipient.WorkspaceID, *recipient.ContactID, date.Now(ctx)); err != nil {
			return err
		}
	}

	return models.FinishCampaignIfDone(ctx, recipient.CampaignID)
}

// suppress stops all further mail to an address after a permanent bounce or a complaint, and marks the contact. A
// provider that refused the sender, not the address, says nothing about the contact.
func suppress(ctx context.Context, stored *models.EmailEvent, event map[string]any) error {
	var reason models.SuppressionReason
	var status models.ContactStatus
	var detail string
	switch {
	case stored.EventType == models.BounceEvent && stored.Refusal != nil:
		return nil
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
	workspace := &models.Workspace{ID: stored.WorkspaceID}
	if err := actions.SuppressAddress(ctx, workspace, stored.Recipient, reason, "ses", origin); err != nil {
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

// countEventUsage leaves out emails refused because of the sender: they aren't bad addresses, and the guardrail that
// pauses a workspace for those would only make it worse.
func countEventUsage(ctx context.Context, region *models.ConnectionRegion, stored *models.EmailEvent) error {
	metric, ok := metrics[stored.EventType]
	if !ok || stored.EventType == models.BounceEvent && stored.Refusal != nil {
		return nil
	}

	return models.CountUsage(ctx, region.WorkspaceID, region.Region, metric, 1)
}

// Prune keeps events for events.retention_days, and SNS ids only as long as SNS might redeliver.
func Prune(ctx context.Context) error {
	days, err := models.Policy[int](ctx, models.PolicyEventsRetentionDays)
	if err != nil {
		return err
	}
	now := date.Now(ctx)

	if _, err := model.Query[models.EmailEvent]().Where("occurred_at", "<", now.AddDate(0, 0, -days)).Delete(ctx); err != nil {
		return err
	}
	if _, err := model.Query[models.ContactEvent]().Where("created_at", "<", now.AddDate(-1, 0, 0)).Delete(ctx); err != nil {
		return err
	}
	_, err = model.Query[models.InboundReceipt]().Where("received_at", "<", now.Add(-receiptsKept)).Delete(ctx)

	return err
}
