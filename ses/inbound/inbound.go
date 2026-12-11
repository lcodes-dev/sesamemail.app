// Package inbound reads the email each region wired for receiving drops in its bucket, and files it into inboxes.
package inbound

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/task"
	"uuid"

	"app/actions"
	"app/aws"
	"app/models"
	"app/services"
	"app/webhooks"
)

const (
	wait          = 10 * time.Second
	batch         = 10
	regionsAtOnce = 8
	// bodyLimit cuts longer bodies; the original stays in the bucket.
	bodyLimit = 1_000_000
)

// Poll is the ses.inbound tick: it reads received email from every region wired for receiving.
func Poll(ctx context.Context) error {
	regions, err := model.Query[models.ConnectionRegion]().
		WhereEq("receiving_status", models.WiringReady).
		WhereNotNull("inbound_queue_url").
		Get(ctx)
	if err != nil {
		return err
	}

	// A region that fails is reported and skipped, so one broken account never holds up everyone else's email.
	return task.Each(ctx, regions, regionsAtOnce, func(ctx context.Context, region models.ConnectionRegion) error {
		_, err := cache.Lock("inbound:"+region.ID.String(), time.Minute).Run(ctx, func(ctx context.Context) error {
			return pollRegion(ctx, &region)
		})
		if err != nil {
			laravel.Report(ctx, fmt.Errorf("read received email in %s for connection %s: %w", region.Region, region.AwsConnectionID, err))
		}

		return nil
	})
}

func pollRegion(ctx context.Context, region *models.ConnectionRegion) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	messages, err := driver.Receive(ctx, region.Target(), *region.InboundQueueURL, batch, wait)
	if denied, ok := errors.AsType[*aws.AccessDenied](err); ok {
		return models.DegradeConnection(ctx, region.AwsConnectionID, models.CantReadReceivedEmail(region.Region), denied.Error())
	} else if err != nil {
		return err
	}
	if err := models.RestoreConnection(ctx, region.AwsConnectionID, models.CantReadReceivedEmail(region.Region)); err != nil {
		return err
	}

	// A message that fails stays in the queue: SQS redelivers it, and moves it to the dead-letter queue in the end.
	var handled []string
	for _, message := range messages {
		if err := Receive(ctx, region, message); err != nil {
			laravel.Report(ctx, fmt.Errorf("store received email %s from %s: %w", message.MessageID, region.Region, err))
			continue
		}
		handled = append(handled, message.ReceiptHandle)
	}
	if len(handled) == 0 {
		return nil
	}

	return driver.Delete(ctx, region.Target(), *region.InboundQueueURL, handled)
}

type notification struct {
	Receipt struct {
		Recipients   []string
		SpamVerdict  verdict
		VirusVerdict verdict
		SpfVerdict   verdict
		DkimVerdict  verdict
		DmarcVerdict verdict
		Action       struct {
			BucketName string
			ObjectKey  string
		}
	}
}

type verdict struct{ Status string }

func (v verdict) failed() bool { return v.Status == "FAIL" }

// Receive stores one received email, in one transaction: a duplicate SNS delivery is a no-op.
func Receive(ctx context.Context, region *models.ConnectionRegion, message aws.QueueMessage) error {
	var envelope struct {
		MessageID string
		TopicArn  string
		Message   string
	}
	var received notification
	if json.Unmarshal([]byte(message.Body), &envelope) != nil || json.Unmarshal([]byte(envelope.Message), &received) != nil ||
		envelope.MessageID == "" {
		return dropOne(ctx, "inbound_malformed")
	}
	receipt := received.Receipt
	bucket, key := receipt.Action.BucketName, receipt.Action.ObjectKey
	if bucket == "" || key == "" {
		return dropOne(ctx, "inbound_malformed")
	}
	// Which workspace mail belongs to comes from our own records, never from the payload...
	if region.InboundTopicARN == nil || *region.InboundTopicARN != envelope.TopicArn ||
		region.InboundBucket == nil || *region.InboundBucket != bucket ||
		!strings.HasPrefix(key, region.WorkspaceID.String()+"/") {
		return dropOne(ctx, "inbound_unregistered_source")
	}
	if receipt.VirusVerdict.failed() {
		return dropOne(ctx, "inbound_virus")
	}

	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	raw, err := driver.InboundObject(ctx, region.Target(), bucket, key)
	if err != nil {
		return err
	}
	email, ok := Parse(raw)
	if !ok {
		return dropOne(ctx, "inbound_malformed")
	}
	verdicts := models.Verdicts{
		Spf:   receipt.SpfVerdict.failed(),
		Dkim:  receipt.DkimVerdict.failed(),
		Dmarc: receipt.DmarcVerdict.failed(),
		Spam:  receipt.SpamVerdict.failed(),
	}

	type opened struct {
		conversation *models.Conversation
		inbox        *models.Inbox
	}
	var answer []opened
	err = db.Transaction(ctx, func(ctx context.Context) error {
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

		delivered := false
		for _, recipient := range receipt.Recipients {
			inbox, token, err := addressed(ctx, region.WorkspaceID, strings.ToLower(recipient))
			if err != nil {
				return err
			}
			if inbox == nil {
				continue
			}
			delivered = true
			if err := model.Update(ctx, inbox, db.Values{"last_email_at": date.Now(ctx)}); err != nil {
				return err
			}
			confirmed, err := confirmsForward(ctx, inbox, email, verdicts)
			if err != nil {
				return err
			}
			if confirmed {
				continue
			}
			conversation, err := store(ctx, inbox, token, email, verdicts, key)
			if err != nil {
				return err
			}
			if conversation != nil {
				answer = append(answer, opened{conversation, inbox})
			}
		}
		if !delivered {
			return dropOne(ctx, "inbound_unknown_address")
		}

		return nil
	})
	// A sender failing DMARC is likely forged, and an automatic reply would go to whoever was impersonated.
	if err != nil || email.Automatic() || verdicts.Dmarc {
		return err
	}
	for _, opened := range answer {
		if err := actions.AutoReply(ctx, opened.conversation, opened.inbox); err != nil {
			slog.WarnContext(ctx, "automatic reply wasn't sent", "conversation", opened.conversation.ID, "error", err)
		}
	}

	return nil
}

// addressed reads support+c1042@in.acme.io as the Support inbox at acme.io, about conversation #1042.
func addressed(ctx context.Context, workspaceID uuid.UUID, recipient string) (*models.Inbox, models.ReplyToken, error) {
	local, receivingDomain, ok := strings.Cut(recipient, "@")
	if !ok {
		return nil, models.ReplyToken{}, nil
	}
	domain, ok := strings.CutPrefix(receivingDomain, "in.")
	if !ok {
		return nil, models.ReplyToken{}, nil
	}
	localPart, tag, _ := strings.Cut(local, "+")
	token, _ := models.ParseReplyToken(tag)

	receiving, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspaceID).WhereEq("name", receivingDomain).WhereEq("receiving", true).
		Exists(ctx)
	if err != nil || !receiving {
		return nil, token, err
	}
	identity, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspaceID).WhereEq("name", domain).WhereEq("receiving", false).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, token, nil
	} else if err != nil {
		return nil, token, err
	}
	inbox, err := model.Query[models.Inbox]().WhereEq("identity_id", identity.ID).WhereEq("local_part", localPart).First(ctx)
	if db.IsNotFound(err) {
		return nil, token, nil
	}

	return &inbox, token, err
}

var confirmationCode = regexp.MustCompile(`\d{6,10}`)

// forwardConfirmationSenders are the addresses providers send forward confirmations from. Outlook and Microsoft 365
// forward without asking for one.
var forwardConfirmationSenders = []string{"forwarding-noreply@google.com"}

// confirmsForward keeps the code and link a provider emails to confirm a new forward: it goes to the address the
// forward points at, which is Sesame, so the owner finishes the forward here. Only a provider's own sender that
// passes DMARC counts, so nobody can plant a link on the inbox page.
func confirmsForward(ctx context.Context, inbox *models.Inbox, email *Email, verdicts models.Verdicts) (bool, error) {
	if inbox.ForwardConfirmedAt != nil || !inbox.Forwarded || verdicts.Dmarc {
		return false, nil
	}
	if from, _ := email.From(); !slices.Contains(forwardConfirmationSenders, from) {
		return false, nil
	}

	code := confirmationCode.FindString(email.Subject() + " " + email.Text)
	link := ""
	for _, word := range strings.Fields(email.Text) {
		if strings.HasPrefix(word, "https://") {
			link = word
			break
		}
	}
	if code == "" && link == "" {
		return false, nil
	}

	values := db.Values{"forward_code": nil, "forward_link": nil}
	if code != "" {
		values["forward_code"] = code
	}
	if link != "" {
		values["forward_link"] = link
	}

	return true, model.Update(ctx, inbox, values)
}

// store files the email, and returns the conversation when it opened a new one that isn't spam.
func store(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, email *Email, verdicts models.Verdicts, rawKey string) (*models.Conversation, error) {
	fromEmail, fromName := email.From()
	subject := email.Subject()
	if subject == "" {
		subject = "(no subject)"
	}
	inReplyTo := email.IDs("In-Reply-To")
	references := email.IDs("References")
	now := date.Now(ctx)

	conversation, err := threaded(ctx, inbox, token, fromEmail, append(inReplyTo, references...))
	if err != nil {
		return nil, err
	}
	created := conversation == nil
	if created {
		if conversation, err = open(ctx, inbox, token, email, verdicts); err != nil {
			return nil, err
		}
	} else {
		status := models.ConversationOpen
		if conversation.Status == models.ConversationSpam {
			status = models.ConversationSpam
		}
		err := model.Update(ctx, conversation, db.Values{
			"status":          status,
			"preview":         models.PreviewOf(email.Text),
			"last_from_us":    false,
			"last_message_at": now,
		})
		if err != nil {
			return nil, err
		}
	}

	stored := models.ConversationMessage{
		ConversationID: conversation.ID,
		WorkspaceID:    inbox.WorkspaceID,
		Kind:           models.InboundMessage,
		FromEmail:      fromEmail,
		FromName:       fromName,
		ToAddresses:    db.NewJSON(email.AddressStrings("To")),
		CcAddresses:    db.NewJSON(email.AddressStrings("Cc")),
		Subject:        subject,
		Text:           truncate(email.Text),
		Verdicts:       db.NewJSON(verdicts),
		Attachments:    db.NewJSON(email.AttachmentList()),
		RawKey:         &rawKey,
	}
	if email.HTML != "" {
		stored.HTML = new(truncate(Sanitize(email.HTML)))
	}
	if ids := email.IDs("Message-ID"); len(ids) > 0 {
		stored.MessageIDHeader = &ids[0]
	}
	if len(inReplyTo) > 0 {
		stored.InReplyTo = &inReplyTo[0]
	}
	if len(references) > 0 {
		stored.References = new(strings.Join(references, " "))
	}
	if err := model.Create(ctx, &stored); err != nil {
		return nil, err
	}

	workspace, err := model.Find[models.Workspace](ctx, inbox.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if created {
		if err := webhooks.Notify(ctx, &workspace, "conversation.created", nil, conversation.WebhookData()); err != nil {
			return nil, err
		}
	}

	err = webhooks.Notify(ctx, &workspace, "inbound.received", nil, map[string]any{
		"id":                  stored.ID,
		"conversation_id":     conversation.ID,
		"conversation_number": conversation.Number,
		"from":                stored.FromEmail,
		"to":                  stored.ToAddresses.V,
		"subject":             stored.Subject,
		"text":                stored.Text,
		"attachments":         stored.Attachments.V,
	})
	if err != nil || !created || conversation.Status == models.ConversationSpam {
		return nil, err
	}

	return conversation, nil
}

func open(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, email *Email, verdicts models.Verdicts) (*models.Conversation, error) {
	fromEmail, fromName := email.From()
	number, err := models.NextConversationNumber(ctx, inbox.WorkspaceID)
	if err != nil {
		return nil, err
	}
	contact, err := contactFor(ctx, inbox.WorkspaceID, fromEmail, fromName)
	if err != nil {
		return nil, err
	}

	conversation := models.Conversation{
		WorkspaceID:   inbox.WorkspaceID,
		InboxID:       inbox.ID,
		Number:        number,
		Subject:       email.Subject(),
		Status:        models.ConversationOpen,
		Priority:      models.NoPriority,
		CustomerEmail: fromEmail,
		CustomerName:  fromName,
		Preview:       models.PreviewOf(email.Text),
		LastMessageAt: date.Now(ctx),
	}
	if conversation.Subject == "" {
		conversation.Subject = "(no subject)"
	}
	if verdicts.Spam {
		conversation.Status = models.ConversationSpam
	}
	if contact != nil {
		conversation.ContactID = &contact.ID
	}
	if token.Campaign != uuid.Nil() {
		campaign, err := model.Query[models.Campaign]().WhereEq("id", token.Campaign).WhereEq("workspace_id", inbox.WorkspaceID).First(ctx)
		if err == nil {
			conversation.CampaignID = &campaign.ID
		} else if !db.IsNotFound(err) {
			return nil, err
		}
	}

	return &conversation, model.Create(ctx, &conversation)
}

// threaded is the conversation a token names, else the one whose message the email answers. A token without a
// valid signature (a guess, or one from before tokens were signed) counts only from the conversation's customer.
func threaded(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, fromEmail string, ids []string) (*models.Conversation, error) {
	if token.Conversation != 0 {
		conversation, err := model.Query[models.Conversation]().
			WhereEq("workspace_id", inbox.WorkspaceID).WhereEq("inbox_id", inbox.ID).WhereEq("number", token.Conversation).First(ctx)
		if err == nil && (token.SignedFor(ctx, inbox) || conversation.CustomerEmail == fromEmail) {
			return &conversation, nil
		} else if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	answered, err := model.Query[models.ConversationMessage]().
		WhereEq("workspace_id", inbox.WorkspaceID).WhereIn("message_id_header", ids).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	conversation, err := model.Find[models.Conversation](ctx, answered.ConversationID)

	return &conversation, err
}

// contactFor matches who wrote in to the audience, adding them without joining any list when they're new.
func contactFor(ctx context.Context, workspaceID uuid.UUID, email string, name *string) (*models.Contact, error) {
	if email == "" {
		return nil, nil
	}
	contact, err := model.Query[models.Contact]().WhereEq("workspace_id", workspaceID).WhereEq("email", email).First(ctx)
	if err == nil {
		return &contact, nil
	} else if !db.IsNotFound(err) {
		return nil, err
	}

	contact = models.Contact{WorkspaceID: workspaceID, Email: email, Name: name}

	return &contact, model.Create(ctx, &contact)
}

var policy = func() *bluemonday.Policy {
	policy := bluemonday.UGCPolicy()
	policy.AllowURLSchemes("http", "https", "mailto", "cid", "data")
	policy.AllowDataURIImages()
	policy.RequireNoReferrerOnLinks(true)
	policy.AllowStyling()

	return policy
}()

// Sanitize strips scripts and handlers from received HTML; the page itself holds remote images back until asked.
func Sanitize(html string) string {
	return policy.Sanitize(html)
}

func truncate(text string) string {
	if len(text) <= bodyLimit {
		return text
	}
	end := bodyLimit
	for end > 0 && !utf8Start(text[end]) {
		end--
	}

	return text[:end]
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

func dropOne(ctx context.Context, reason string) error {
	_, err := db.Exec(ctx, `
		insert into ingest_drops (day, reason, count) values (?, ?, 1)
		on conflict (day, reason) do update set count = ingest_drops.count + 1`,
		date.Of(date.Now(ctx)), reason)

	return err
}
