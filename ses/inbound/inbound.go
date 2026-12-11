// Package inbound reads the email each region wired for receiving drops in its bucket, and files it into inboxes.
package inbound

import (
	"cmp"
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
	"app/notifications"
	"app/services"
	"app/webhooks"
)

const (
	// regionsAtOnce is high because each region's poll is one idle long-poll request.
	regionsAtOnce = 256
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

	err = aws.Drain(ctx, driver, region.Target(), *region.InboundQueueURL, func(ctx context.Context, message aws.QueueMessage) error {
		return Receive(ctx, region, message)
	})
	if denied, ok := errors.AsType[*aws.AccessDenied](err); ok {
		return notifications.DegradeConnection(ctx, region.AwsConnectionID, models.CantReadReceivedEmail(region.Region), denied.Error())
	} else if err != nil {
		return err
	}

	return models.RestoreConnection(ctx, region.AwsConnectionID, models.CantReadReceivedEmail(region.Region))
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
	receipt, dropReason := parseReceipt(region, message)
	if dropReason != "" {
		return models.CountDrop(ctx, dropReason)
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	raw, err := driver.InboundObject(ctx, region.Target(), receipt.bucket, receipt.key)
	if err != nil {
		return err
	}
	email, ok := Parse(raw)
	if !ok {
		return models.CountDrop(ctx, "inbound_malformed")
	}

	var opened []openedConversation
	err = db.Transaction(ctx, func(ctx context.Context) (err error) {
		if first, err := models.FirstReceipt(ctx, receipt.snsMessageID, region.ID); err != nil || !first {
			return err
		}
		opened, err = deliverToInboxes(ctx, region, receipt, email)

		return err
	})
	// A sender failing DMARC is likely forged, and an automatic reply would go to whoever was impersonated.
	if err != nil || email.Automatic() || receipt.verdicts.Dmarc {
		return err
	}
	for _, conversation := range opened {
		if err := actions.AutoReply(ctx, conversation.conversation, conversation.inbox); err != nil {
			slog.WarnContext(ctx, "automatic reply wasn't sent", "conversation", conversation.conversation.ID, "error", err)
		}
	}

	return nil
}

// inboundReceipt is what SES says about one received email, read from its SNS envelope.
type inboundReceipt struct {
	snsMessageID string
	recipients   []string
	bucket       string
	key          string
	verdicts     models.Verdicts
}

// parseReceipt reads the receipt out of its envelope, or says why the email is dropped. Which workspace mail
// belongs to comes from Sesame's own records (topic, bucket, key prefix), never from the payload.
func parseReceipt(region *models.ConnectionRegion, message aws.QueueMessage) (inboundReceipt, string) {
	var envelope struct {
		MessageID string
		TopicArn  string
		Message   string
	}
	var received notification
	if json.Unmarshal([]byte(message.Body), &envelope) != nil || json.Unmarshal([]byte(envelope.Message), &received) != nil ||
		envelope.MessageID == "" {
		return inboundReceipt{}, "inbound_malformed"
	}
	receipt := received.Receipt
	bucket, key := receipt.Action.BucketName, receipt.Action.ObjectKey
	if bucket == "" || key == "" {
		return inboundReceipt{}, "inbound_malformed"
	}
	if region.InboundTopicARN == nil || *region.InboundTopicARN != envelope.TopicArn ||
		region.InboundBucket == nil || *region.InboundBucket != bucket ||
		!strings.HasPrefix(key, region.WorkspaceID.String()+"/") {
		return inboundReceipt{}, "inbound_unregistered_source"
	}
	if receipt.VirusVerdict.failed() {
		return inboundReceipt{}, "inbound_virus"
	}

	return inboundReceipt{
		snsMessageID: envelope.MessageID,
		recipients:   receipt.Recipients,
		bucket:       bucket,
		key:          key,
		verdicts: models.Verdicts{
			Spf:   receipt.SpfVerdict.failed(),
			Dkim:  receipt.DkimVerdict.failed(),
			Dmarc: receipt.DmarcVerdict.failed(),
			Spam:  receipt.SpamVerdict.failed(),
		},
	}, ""
}

// openedConversation is a conversation a received email opened, which may get the inbox's automatic reply.
type openedConversation struct {
	conversation *models.Conversation
	inbox        *models.Inbox
}

// deliverToInboxes files the email in each inbox it was addressed to. A forward confirmation is kept on its inbox
// instead of opening a conversation.
func deliverToInboxes(ctx context.Context, region *models.ConnectionRegion, receipt inboundReceipt, email *Email) ([]openedConversation, error) {
	var opened []openedConversation
	delivered := false
	for _, recipient := range receipt.recipients {
		inbox, token, err := inboxForRecipient(ctx, region.WorkspaceID, strings.ToLower(recipient))
		if err != nil {
			return nil, err
		}
		if inbox == nil {
			continue
		}
		delivered = true
		if err := model.Update(ctx, inbox, db.Values{"last_email_at": date.Now(ctx)}); err != nil {
			return nil, err
		}
		confirmed, err := confirmsForward(ctx, inbox, email, receipt.verdicts)
		if err != nil {
			return nil, err
		}
		if confirmed {
			continue
		}
		conversation, err := storeInboundMessage(ctx, inbox, token, email, receipt.verdicts, receipt.key)
		if err != nil {
			return nil, err
		}
		if conversation != nil {
			opened = append(opened, openedConversation{conversation, inbox})
		}
	}
	if !delivered {
		return nil, models.CountDrop(ctx, "inbound_unknown_address")
	}

	return opened, nil
}

// inboxForRecipient reads support+c1042@in.acme.io as the Support inbox at acme.io, about conversation #1042.
func inboxForRecipient(ctx context.Context, workspaceID uuid.UUID, recipient string) (*models.Inbox, models.ReplyToken, error) {
	local, receivingDomain, ok := strings.Cut(recipient, "@")
	if !ok {
		return nil, models.ReplyToken{}, nil
	}
	localPart, tag, _ := strings.Cut(local, "+")
	token, _ := models.ParseReplyToken(tag)

	identity, err := inboundDomain(ctx, workspaceID, receivingDomain)
	if err != nil || identity == nil {
		return nil, token, err
	}
	inbox, err := model.Query[models.Inbox]().WhereEq("identity_id", identity.ID).WhereEq("local_part", localPart).First(ctx)
	if db.IsNotFound(err) {
		return nil, token, nil
	}

	return &inbox, token, err
}

// inboundDomain is the domain whose inboxes mail to receivingDomain is for: itself when it receives directly, or
// the domain an in. sub-domain was set up for.
func inboundDomain(ctx context.Context, workspaceID uuid.UUID, receivingDomain string) (*models.Identity, error) {
	domains := func(name string) *model.Builder[models.Identity] {
		return model.Query[models.Identity]().WhereEq("workspace_id", workspaceID).WhereEq("name", name).WhereEq("receiving", false)
	}

	direct, err := domains(receivingDomain).WhereEq("receives_directly", true).First(ctx)
	if err == nil {
		return &direct, nil
	} else if !db.IsNotFound(err) {
		return nil, err
	}
	name, ok := strings.CutPrefix(receivingDomain, "in.")
	if !ok {
		return nil, nil
	}
	receiving, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspaceID).WhereEq("name", receivingDomain).WhereEq("receiving", true).
		Exists(ctx)
	if err != nil || !receiving {
		return nil, err
	}
	domain, err := domains(name).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &domain, err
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

// storeInboundMessage files the email, and returns the conversation when it opened a new one that isn't spam.
func storeInboundMessage(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, email *Email, verdicts models.Verdicts, rawKey string) (*models.Conversation, error) {
	fromEmail, _ := email.From()
	conversation, err := conversationForReply(ctx, inbox, token, fromEmail, append(email.IDs("In-Reply-To"), email.IDs("References")...))
	if err != nil {
		return nil, err
	}
	created := conversation == nil
	if created {
		conversation, err = openConversation(ctx, inbox, token, email, verdicts)
	} else {
		err = reopenConversation(ctx, conversation, email)
	}
	if err != nil {
		return nil, err
	}

	stored := inboundMessageOf(conversation, email, verdicts, rawKey)
	if err := model.Create(ctx, &stored); err != nil {
		return nil, err
	}
	if err := announceInbound(ctx, conversation, &stored, created); err != nil {
		return nil, err
	}
	if !created || conversation.Status == models.ConversationSpam {
		return nil, nil
	}

	return conversation, nil
}

// reopenConversation puts a reply to an existing conversation back in the open list, unless it was marked spam.
func reopenConversation(ctx context.Context, conversation *models.Conversation, email *Email) error {
	status := models.ConversationOpen
	if conversation.Status == models.ConversationSpam {
		status = models.ConversationSpam
	}

	return model.Update(ctx, conversation, db.Values{
		"status":          status,
		"preview":         models.PreviewOf(email.Text),
		"last_from_us":    false,
		"unread":          true,
		"last_message_at": date.Now(ctx),
	})
}

func inboundMessageOf(conversation *models.Conversation, email *Email, verdicts models.Verdicts, rawKey string) models.ConversationMessage {
	fromEmail, fromName := email.From()
	stored := models.ConversationMessage{
		ConversationID: conversation.ID,
		WorkspaceID:    conversation.WorkspaceID,
		Kind:           models.InboundMessage,
		FromEmail:      fromEmail,
		FromName:       fromName,
		ToAddresses:    db.NewJSON(email.AddressStrings("To")),
		CcAddresses:    db.NewJSON(email.AddressStrings("Cc")),
		Subject:        cmp.Or(email.Subject(), "(no subject)"),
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
	if inReplyTo := email.IDs("In-Reply-To"); len(inReplyTo) > 0 {
		stored.InReplyTo = &inReplyTo[0]
	}
	if references := email.IDs("References"); len(references) > 0 {
		stored.References = new(strings.Join(references, " "))
	}

	return stored
}

// announceInbound sends the workspace's webhooks for the received message, and for the conversation when it is new.
func announceInbound(ctx context.Context, conversation *models.Conversation, stored *models.ConversationMessage, created bool) error {
	workspace, err := model.Find[models.Workspace](ctx, conversation.WorkspaceID)
	if err != nil {
		return err
	}
	if created {
		if err := webhooks.Notify(ctx, &workspace, "conversation.created", nil, conversation.WebhookData()); err != nil {
			return err
		}
	}

	return webhooks.Notify(ctx, &workspace, "inbound.received", nil, map[string]any{
		"id":                  stored.ID,
		"conversation_id":     conversation.ID,
		"conversation_number": conversation.Number,
		"from":                stored.FromEmail,
		"to":                  stored.ToAddresses.V,
		"subject":             stored.Subject,
		"text":                stored.Text,
		"attachments":         stored.Attachments.V,
	})
}

func openConversation(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, email *Email, verdicts models.Verdicts) (*models.Conversation, error) {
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
		Unread:        true,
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

// conversationForReply is the conversation a token names, else the one whose message the email answers. A token without a
// valid signature (a guess, or one from before tokens were signed) counts only from the conversation's customer.
func conversationForReply(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, fromEmail string, ids []string) (*models.Conversation, error) {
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
