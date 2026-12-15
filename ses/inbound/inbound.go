// Package inbound reads the email each region wired for receiving drops in its bucket, and files it into inboxes.
package inbound

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/aws"
	"app/billing"
	"app/email"
	"app/models"
	"app/services"
	"app/ses"
)

// Poll is the ses.inbound tick: it files mail held for workspaces that have Inbox again, and reads received email
// from every active region wired for receiving.
func Poll(ctx context.Context) error {
	if err := ReleaseHeld(ctx); err != nil {
		slog.ErrorContext(ctx, "held mail wasn't filed", "error", err)
	}
	regions, err := model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		WhereEq("receiving_status", models.WiringReady).
		WhereNotNull("inbound_queue_url").
		Get(ctx)
	if err != nil {
		return err
	}

	return ses.PollRegions(ctx, regions, ses.RegionPoller{
		LockPrefix: "inbound",
		Operation:  "read received email",
		QueueURL:   func(r *models.ConnectionRegion) string { return *r.InboundQueueURL },
		Problem:    models.CantReadReceivedEmail,
		Handle:     Receive,
	})
}

// Receive stores one received email, in one transaction: a duplicate SNS delivery is a no-op. Mail for a workspace
// whose plan has no Inbox is held, unseen, until Inbox is back.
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
	parsed, ok := email.Parse(raw)
	if !ok {
		return models.CountDrop(ctx, "inbound_malformed")
	}
	inPlan, err := receivesMail(ctx, region.WorkspaceID)
	if err != nil {
		return err
	}

	var opened []openedConversation
	err = db.Transaction(ctx, func(ctx context.Context) (err error) {
		if first, err := models.FirstReceipt(ctx, receipt.snsMessageID, region.ID); err != nil || !first {
			return err
		}
		if !inPlan {
			return hold(ctx, region, receipt, raw)
		}
		opened, err = deliverToInboxes(ctx, region, receipt, parsed, date.Now(ctx))

		return err
	})
	// A sender failing DMARC is likely forged, and an automatic reply would go to whoever was impersonated.
	if err != nil || parsed.Automatic() || receipt.verdicts.Dmarc {
		return err
	}
	for _, conversation := range opened {
		if err := actions.AutoReply(ctx, conversation.conversation, conversation.inbox); err != nil {
			slog.WarnContext(ctx, "automatic reply wasn't sent", "conversation", conversation.conversation.ID, "error", err)
		}
	}

	return nil
}

// receivesMail is false once the workspace's plan no longer has the Inbox add-on: its mail is held until Inbox is
// added back.
func receivesMail(ctx context.Context, workspaceID uuid.UUID) (bool, error) {
	workspace, err := model.Find[models.Workspace](ctx, workspaceID)
	if err != nil {
		return false, err
	}
	gate, err := billing.GateOf(ctx, &workspace)

	return gate.Has(models.Mailboxes), err
}

// hold keeps the email for later, raw, when it's addressed to one of the workspace's inboxes.
func hold(ctx context.Context, region *models.ConnectionRegion, receipt inboundReceipt, raw []byte) error {
	addressed := false
	for _, recipient := range receipt.recipients {
		inbox, _, err := inboxForRecipient(ctx, region.WorkspaceID, strings.ToLower(recipient))
		if err != nil {
			return err
		}
		addressed = addressed || inbox != nil
	}
	if !addressed {
		return models.CountDrop(ctx, "inbound_unknown_address")
	}

	return model.Create(ctx, &models.HeldEmail{
		WorkspaceID:        region.WorkspaceID,
		ConnectionRegionID: region.ID,
		ObjectKey:          receipt.key,
		Recipients:         db.NewJSON(receipt.recipients),
		Verdicts:           db.NewJSON(receipt.verdicts),
		Raw:                raw,
	})
}

const releaseLimit = 100

// ReleaseHeld files the mail held for each workspace that has Inbox again, as it would have been on arrival but
// without automatic replies: the customer wrote a while ago.
func ReleaseHeld(ctx context.Context) error {
	workspaceIDs, err := model.Query[models.HeldEmail]().Distinct().Pluck[uuid.UUID](ctx, "workspace_id")
	if err != nil {
		return err
	}
	for _, workspaceID := range workspaceIDs {
		inPlan, err := receivesMail(ctx, workspaceID)
		if err != nil {
			slog.ErrorContext(ctx, "couldn't check held mail plan", "workspace", workspaceID, "error", err)
			continue
		}
		if !inPlan {
			continue
		}
		if err := releaseWorkspace(ctx, workspaceID); err != nil {
			slog.ErrorContext(ctx, "held mail wasn't filed", "workspace", workspaceID, "error", err)
			continue
		}
	}

	return nil
}

func releaseWorkspace(ctx context.Context, workspaceID uuid.UUID) error {
	for range releaseLimit {
		claimed, err := releaseNext(ctx, workspaceID)
		if err != nil || !claimed {
			return err
		}
	}

	return nil
}

func releaseNext(ctx context.Context, workspaceID uuid.UUID) (bool, error) {
	var claimed bool
	err := db.Transaction(ctx, func(ctx context.Context) error {
		held, err := model.Query[models.HeldEmail]().
			WhereEq("workspace_id", workspaceID).
			OrderBy("created_at").
			OrderBy("id").
			LockForUpdate().
			SkipLocked().
			First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		claimed = true
		if err := model.Delete(ctx, &held); err != nil {
			return err
		}
		parsed, ok := email.Parse(held.Raw)
		if !ok {
			return models.CountDrop(ctx, "inbound_malformed")
		}
		region, err := model.Find[models.ConnectionRegion](ctx, held.ConnectionRegionID)
		if err != nil {
			return err
		}
		receipt := inboundReceipt{recipients: held.Recipients.V, key: held.ObjectKey, verdicts: held.Verdicts.V}
		_, err = deliverToInboxes(ctx, &region, receipt, parsed, held.CreatedAt)

		return err
	})

	return claimed, err
}

// openedConversation is a conversation a received email opened, which may get the inbox's automatic reply.
type openedConversation struct {
	conversation *models.Conversation
	inbox        *models.Inbox
}

// deliverToInboxes files the email in each inbox it was addressed to. A forward confirmation is kept on its inbox
// instead of opening a conversation.
func deliverToInboxes(ctx context.Context, region *models.ConnectionRegion, receipt inboundReceipt, parsed *email.Parsed, receivedAt time.Time) ([]openedConversation, error) {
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
		if inbox.LastEmailAt == nil || receivedAt.After(*inbox.LastEmailAt) {
			if err := model.Update(ctx, inbox, db.Values{"last_email_at": receivedAt}); err != nil {
				return nil, err
			}
		}
		confirmed, err := confirmsForward(ctx, inbox, parsed, receipt.verdicts)
		if err != nil {
			return nil, err
		}
		if confirmed {
			continue
		}
		conversation, err := storeInboundMessage(ctx, inbox, token, parsed, receipt.verdicts, receipt.key, receivedAt)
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

// confirmsForward keeps the code and link a provider emails to confirm a new forward: it goes to the address the
// forward points at, which is Sesame, so the owner finishes the forward here. Only a provider's own sender that
// passes DMARC counts, so nobody can plant a link on the inbox page.
func confirmsForward(ctx context.Context, inbox *models.Inbox, parsed *email.Parsed, verdicts models.Verdicts) (bool, error) {
	if inbox.ForwardConfirmedAt != nil || !inbox.Forwarded || verdicts.Dmarc {
		return false, nil
	}
	if from, _ := parsed.From(); !slices.Contains(forwardConfirmationSenders, from) {
		return false, nil
	}

	code := confirmationCode.FindString(parsed.Subject() + " " + parsed.Text)
	link := ""
	for _, word := range strings.Fields(parsed.Text) {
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
func storeInboundMessage(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, parsed *email.Parsed, verdicts models.Verdicts, rawKey string, receivedAt time.Time) (*models.Conversation, error) {
	fromEmail, _ := parsed.From()
	conversation, err := conversationForReply(ctx, inbox, token, fromEmail, append(parsed.IDs("In-Reply-To"), parsed.IDs("References")...))
	if err != nil {
		return nil, err
	}
	created := conversation == nil
	if created {
		conversation, err = openConversation(ctx, inbox, token, parsed, verdicts, receivedAt)
	} else {
		err = reopenConversation(ctx, conversation, parsed, receivedAt)
	}
	if err != nil {
		return nil, err
	}

	stored := inboundMessageOf(conversation, parsed, verdicts, rawKey, receivedAt)
	if err := model.Create(ctx, &stored); err != nil {
		return nil, err
	}
	if !created || conversation.Status == models.ConversationSpam {
		return nil, nil
	}

	return conversation, nil
}

// reopenConversation puts a reply to an existing conversation back in the open list, unless it was marked spam.
func reopenConversation(ctx context.Context, conversation *models.Conversation, parsed *email.Parsed, receivedAt time.Time) error {
	status := models.ConversationOpen
	if conversation.Status == models.ConversationSpam {
		status = models.ConversationSpam
	}

	values := db.Values{
		"status":       status,
		"preview":      models.PreviewOf(parsed.Text),
		"last_from_us": false,
		"unread":       true,
	}
	if receivedAt.After(conversation.LastMessageAt) {
		values["last_message_at"] = receivedAt
	}

	return model.Update(ctx, conversation, values)
}

func inboundMessageOf(conversation *models.Conversation, parsed *email.Parsed, verdicts models.Verdicts, rawKey string, receivedAt time.Time) models.ConversationMessage {
	fromEmail, fromName := parsed.From()
	stored := models.ConversationMessage{
		ConversationID: conversation.ID,
		WorkspaceID:    conversation.WorkspaceID,
		Kind:           models.InboundMessage,
		FromEmail:      fromEmail,
		FromName:       fromName,
		ToAddresses:    db.NewJSON(parsed.AddressStrings("To")),
		CcAddresses:    db.NewJSON(parsed.AddressStrings("Cc")),
		Subject:        cmp.Or(parsed.Subject(), "(no subject)"),
		Text:           truncate(parsed.Text),
		Verdicts:       db.NewJSON(verdicts),
		Attachments:    db.NewJSON(attachmentsOf(parsed.Attachments)),
		RawKey:         &rawKey,
		CreatedAt:      receivedAt,
	}
	if parsed.HTML != "" {
		stored.HTML = new(truncate(Sanitize(parsed.HTML)))
	}
	if ids := parsed.IDs("Message-ID"); len(ids) > 0 {
		stored.MessageIDHeader = &ids[0]
	}
	if inReplyTo := parsed.IDs("In-Reply-To"); len(inReplyTo) > 0 {
		stored.InReplyTo = &inReplyTo[0]
	}
	if references := parsed.IDs("References"); len(references) > 0 {
		stored.References = new(strings.Join(references, " "))
	}

	return stored
}

func attachmentsOf(parts []email.Part) []models.Attachment {
	attachments := []models.Attachment{}
	for _, part := range parts {
		attachments = append(attachments, models.Attachment{
			Filename:    part.Filename,
			ContentType: part.ContentType,
			Size:        int64(len(part.Body)),
		})
	}

	return attachments
}

func openConversation(ctx context.Context, inbox *models.Inbox, token models.ReplyToken, parsed *email.Parsed, verdicts models.Verdicts, receivedAt time.Time) (*models.Conversation, error) {
	fromEmail, fromName := parsed.From()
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
		Subject:       parsed.Subject(),
		Status:        models.ConversationOpen,
		Priority:      models.NoPriority,
		CustomerEmail: fromEmail,
		CustomerName:  fromName,
		Preview:       models.PreviewOf(parsed.Text),
		Unread:        true,
		LastMessageAt: receivedAt,
		CreatedAt:     receivedAt,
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
	contact, _, err := model.FirstOrCreate[models.Contact](ctx,
		db.Values{"workspace_id": workspaceID, "email": email},
		db.Values{"name": name},
	)

	return &contact, err
}
