// Package inbound reads the email each region wired for receiving drops in its bucket, and files it into inboxes.
package inbound

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/task"
	"uuid"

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

	return task.Each(ctx, regions, regionsAtOnce, func(ctx context.Context, region models.ConnectionRegion) error {
		_, err := cache.Lock("inbound:"+region.ID.String(), time.Minute).Run(ctx, func(ctx context.Context) error {
			return pollRegion(ctx, &region)
		})

		return err
	})
}

func pollRegion(ctx context.Context, region *models.ConnectionRegion) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	messages, err := driver.Receive(ctx, region.Target(), *region.InboundQueueURL, batch, wait)
	if err != nil {
		return err
	}
	var handled []string
	for _, message := range messages {
		if err := Receive(ctx, region, message); err != nil {
			return err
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
			confirmed, err := confirmsForward(ctx, inbox, email)
			if err != nil {
				return err
			}
			if confirmed {
				continue
			}
			if err := store(ctx, inbox, token, email, verdicts, key); err != nil {
				return err
			}
		}
		if !delivered {
			return dropOne(ctx, "inbound_unknown_address")
		}

		return nil
	})
}

// Token is what a plus address points at: replies carry their conversation, campaign sends their campaign.
type Token struct {
	Conversation int32
	Campaign     uuid.UUID
}

func ParseToken(value string) (Token, bool) {
	if number, ok := strings.CutPrefix(value, "c"); ok {
		parsed, err := strconv.ParseInt(number, 10, 32)
		return Token{Conversation: int32(parsed)}, err == nil
	}
	if id, ok := strings.CutPrefix(value, "k"); ok {
		parsed, err := uuid.Parse(id)
		return Token{Campaign: parsed}, err == nil
	}

	return Token{}, false
}

func (t Token) tag() string {
	if t.Conversation != 0 {
		return fmt.Sprintf("c%d", t.Conversation)
	}

	return "k" + t.Campaign.String()
}

// ReplyAddress is where an answer to something we sent comes back, and what it belongs to: support+c1042@in.acme.io.
func ReplyAddress(inbox *models.Inbox, domain string, token Token) string {
	return inbox.LocalPart + "+" + token.tag() + "@" + models.ReceivingFor(domain)
}

// addressed reads support+c1042@in.acme.io as the Support inbox at acme.io, about conversation #1042.
func addressed(ctx context.Context, workspaceID uuid.UUID, recipient string) (*models.Inbox, Token, error) {
	local, receivingDomain, ok := strings.Cut(recipient, "@")
	if !ok {
		return nil, Token{}, nil
	}
	domain, ok := strings.CutPrefix(receivingDomain, "in.")
	if !ok {
		return nil, Token{}, nil
	}
	localPart, tag, _ := strings.Cut(local, "+")
	token, _ := ParseToken(tag)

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

// confirmsForward keeps the code and link Gmail and Outlook email to confirm a new forward: they send it to the
// address the forward goes to, which is Sesame, so the owner finishes the forward here.
func confirmsForward(ctx context.Context, inbox *models.Inbox, email *Email) (bool, error) {
	if inbox.ForwardConfirmedAt != nil || !inbox.Forwarded {
		return false, nil
	}
	from, _ := email.From()
	subject := strings.ToLower(email.Subject())
	fromProvider := false
	for _, provider := range []string{"google.com", "microsoft.com", "outlook.com"} {
		fromProvider = fromProvider || strings.HasSuffix(from, "@"+provider) || strings.HasSuffix(from, "."+provider)
	}
	if !fromProvider || !strings.Contains(subject, "confirm") {
		return false, nil
	}

	values := db.Values{"forward_code": nil, "forward_link": nil}
	if code := confirmationCode.FindString(subject + " " + email.Text); code != "" {
		values["forward_code"] = code
	}
	for _, word := range strings.Fields(email.Text) {
		if strings.HasPrefix(word, "https://") {
			values["forward_link"] = word
			break
		}
	}

	return true, model.Update(ctx, inbox, values)
}

func store(ctx context.Context, inbox *models.Inbox, token Token, email *Email, verdicts models.Verdicts, rawKey string) error {
	fromEmail, fromName := email.From()
	subject := email.Subject()
	if subject == "" {
		subject = "(no subject)"
	}
	inReplyTo := email.IDs("In-Reply-To")
	references := email.IDs("References")
	now := date.Now(ctx)

	conversation, err := threaded(ctx, inbox, token, append(inReplyTo, references...))
	if err != nil {
		return err
	}
	created := conversation == nil
	if created {
		if conversation, err = open(ctx, inbox, token, email, verdicts); err != nil {
			return err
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
			return err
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
		return err
	}

	workspace, err := model.Find[models.Workspace](ctx, inbox.WorkspaceID)
	if err != nil {
		return err
	}
	if created {
		if err := webhooks.Notify(ctx, &workspace, "conversation.created", nil, ConversationData(conversation)); err != nil {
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

func open(ctx context.Context, inbox *models.Inbox, token Token, email *Email, verdicts models.Verdicts) (*models.Conversation, error) {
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

// threaded is the conversation a token names, else the one whose message the email answers.
func threaded(ctx context.Context, inbox *models.Inbox, token Token, ids []string) (*models.Conversation, error) {
	if token.Conversation != 0 {
		conversation, err := model.Query[models.Conversation]().
			WhereEq("workspace_id", inbox.WorkspaceID).WhereEq("number", token.Conversation).First(ctx)
		if err == nil {
			return &conversation, nil
		} else if !db.IsNotFound(err) {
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

func ConversationData(conversation *models.Conversation) map[string]any {
	return map[string]any{
		"id":             conversation.ID,
		"number":         conversation.Number,
		"inbox_id":       conversation.InboxID,
		"subject":        conversation.Subject,
		"status":         conversation.Status,
		"priority":       conversation.Priority,
		"customer_email": conversation.CustomerEmail,
		"assignee_id":    conversation.AssigneeID,
	}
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
