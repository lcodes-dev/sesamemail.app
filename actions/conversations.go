package actions

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
)

// Reply sends a reply to the customer through the inbox's domain, threaded so their answer comes back here. A nil
// author is the inbox itself, for its automatic reply. The send and the conversation's copy of it are stored in one
// transaction, so a reply is never sent without showing in the conversation.
func Reply(ctx context.Context, conversation *models.Conversation, author *models.User, body string, files []models.Attachment) (stored models.ConversationMessage, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		stored, err = reply(ctx, conversation, author, body, files)
		if err != nil {
			return err
		}

		return models.DeleteConversationDraft(ctx, conversation.ID)
	})

	return stored, err
}

// ComposeConversation starts a new conversation with an outbound email through an inbox.
func ComposeConversation(ctx context.Context, workspace *models.Workspace, inbox *models.Inbox, author *models.User, to, subject, body string, files []models.Attachment) (conversation models.Conversation, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		number, err := models.NextConversationNumber(ctx, workspace.ID)
		if err != nil {
			return err
		}
		domain, err := model.Find[models.Identity](ctx, inbox.IdentityID)
		if err != nil {
			return err
		}
		contact, _, err := model.FirstOrCreate[models.Contact](ctx,
			db.Values{"workspace_id": workspace.ID, "email": to},
			db.Values{},
		)
		if err != nil {
			return err
		}
		now := date.Now(ctx)
		status := models.ConversationOpen
		if inbox.ForSupport() {
			status = models.ConversationWaiting
		}
		conversation = models.Conversation{
			WorkspaceID:   workspace.ID,
			InboxID:       inbox.ID,
			Number:        number,
			Subject:       subject,
			Status:        status,
			Priority:      models.NoPriority,
			ContactID:     &contact.ID,
			CustomerEmail: to,
			CustomerName:  contact.Name,
			Preview:       models.PreviewOf(cmp.Or(body, fileNames(files))),
			LastFromUs:    true,
			Unread:        false,
			LastMessageAt: now,
			CreatedAt:     now,
		}
		if err := model.Create(ctx, &conversation); err != nil {
			return err
		}
		text := withSignature(body, inbox.Signature)
		replyTo, err := signedReplyTo(ctx, inbox, &domain, conversation.Number)
		if err != nil {
			return err
		}
		payload := models.Payload{
			From:    inboxFrom(inbox, &domain),
			To:      []string{to},
			ReplyTo: []string{replyTo},
			Subject: subject,
			Text:    &text,
			Files:   toPayloadFiles(files),
		}
		message, _, err := Admit(ctx, workspace, InboxSend, Outgoing{Payload: payload, Region: domain.Region}, "")
		if err != nil {
			return err
		}
		thread := replyThread{inbox: *inbox, domain: domain, workspace: *workspace}
		_, err = storeReplyCopy(ctx, &conversation, &thread, author, payload, files, message.ID)

		return err
	})

	return conversation, err
}

// AllowSender upserts an allow rule for an address, unless it belongs to one of the workspace's own domains.
func AllowSender(ctx context.Context, workspaceID uuid.UUID, email string, userID uuid.UUID) error {
	pattern, ok := models.NormalizeSenderPattern(email)
	if !ok {
		return nil
	}
	own, err := models.BlocksOwnDomain(ctx, workspaceID, pattern)
	if err != nil || own {
		return err
	}
	_, err = models.UpsertSenderRule(ctx, workspaceID, pattern, models.RuleAllow, nil, userID)

	return err
}

func reply(ctx context.Context, conversation *models.Conversation, author *models.User, body string, files []models.Attachment) (models.ConversationMessage, error) {
	thread, err := loadReplyThread(ctx, conversation)
	if err != nil {
		return models.ConversationMessage{}, err
	}
	text := body
	if author != nil {
		text = withSignature(body, thread.inbox.Signature)
	}
	payload, err := composeReply(ctx, conversation, &thread, text, files, author == nil)
	if err != nil {
		return models.ConversationMessage{}, err
	}
	message, _, err := Admit(ctx, &thread.workspace, InboxSend, Outgoing{Payload: payload, Region: thread.domain.Region}, "")
	if err != nil {
		return models.ConversationMessage{}, err
	}
	stored, err := storeReplyCopy(ctx, conversation, &thread, author, payload, files, message.ID)
	if err != nil || author == nil {
		return stored, err
	}

	return stored, markAnsweredBy(ctx, conversation, &thread.inbox, author, cmp.Or(body, fileNames(files)))
}

// RetryReply sends a reply that failed again, as written, and points the conversation's copy at the new send.
func RetryReply(ctx context.Context, conversation *models.Conversation, reply *models.ConversationMessage) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		thread, err := loadReplyThread(ctx, conversation)
		if err != nil {
			return err
		}
		payload, err := composeReply(ctx, conversation, &thread, reply.Text, reply.Attachments.V, reply.AuthorID == nil)
		if err != nil {
			return err
		}
		message, _, err := Admit(ctx, &thread.workspace, InboxSend, Outgoing{Payload: payload, Region: thread.domain.Region}, "")
		if err != nil {
			return err
		}

		return model.Update(ctx, reply, db.Values{"message_id": message.ID})
	})
}

// replyThread is what a reply needs to know about the conversation it answers.
type replyThread struct {
	inbox     models.Inbox
	domain    models.Identity
	workspace models.Workspace
	// latestInbound is the customer's last email, which the reply threads under; nil if they never wrote.
	latestInbound *models.ConversationMessage
}

func loadReplyThread(ctx context.Context, conversation *models.Conversation) (replyThread, error) {
	loaded := *conversation
	if err := model.Load(ctx, &loaded, "inbox.identity", "workspace"); err != nil {
		return replyThread{}, err
	}
	thread := replyThread{
		inbox:     *loaded.Inbox,
		domain:    *loaded.Inbox.Identity,
		workspace: *loaded.Workspace,
	}
	latest, err := model.Related[models.ConversationMessage](conversation, "messages").
		WhereEq("kind", models.InboundMessage).OrderByDesc("created_at").First(ctx)
	if db.IsNotFound(err) {
		return thread, nil
	}
	thread.latestInbound = &latest

	return thread, err
}

// composeReply addresses the reply from the inbox, with a signed reply-to so the customer's answer comes back to
// this conversation.
func composeReply(ctx context.Context, conversation *models.Conversation, thread *replyThread, text string, files []models.Attachment, automatic bool) (models.Payload, error) {
	replyTo, err := signedReplyTo(ctx, &thread.inbox, &thread.domain, conversation.Number)
	if err != nil {
		return models.Payload{}, err
	}
	subject := conversation.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}

	return models.Payload{
		From:    inboxFrom(&thread.inbox, &thread.domain),
		To:      []string{conversation.CustomerEmail},
		ReplyTo: []string{replyTo},
		Subject: subject,
		Text:    &text,
		Headers: threading(thread.latestInbound, automatic),
		Files:   toPayloadFiles(files),
	}, nil
}

func withSignature(body string, signature *string) string {
	if signature != nil && strings.TrimSpace(*signature) != "" {
		return strings.TrimLeft(body+"\n\n", "\n") + *signature
	}

	return body
}

func toPayloadFiles(files []models.Attachment) []models.File {
	sent := make([]models.File, len(files))
	for i, file := range files {
		sent[i] = models.File{Filename: file.Filename, ContentType: file.ContentType, Path: file.Path}
	}

	return sent
}

func signedReplyTo(ctx context.Context, inbox *models.Inbox, domain *models.Identity, number int32) (string, error) {
	token, err := models.SignedConversationToken(ctx, inbox, number)
	if err != nil {
		return "", err
	}

	return models.ReplyAddress(ctx, inbox, domain, token)
}

func inboxFrom(inbox *models.Inbox, domain *models.Identity) string {
	return inbox.Name + " <" + inbox.Address(domain.Name) + ">"
}

// storeReplyCopy is the conversation's copy of the reply, linked to the message that sends it.
func storeReplyCopy(ctx context.Context, conversation *models.Conversation, thread *replyThread, author *models.User, payload models.Payload, files []models.Attachment, messageID uuid.UUID) (models.ConversationMessage, error) {
	label := "Automatic reply"
	if author != nil {
		label = author.Name
	}
	stored := models.ConversationMessage{
		ConversationID: conversation.ID,
		WorkspaceID:    conversation.WorkspaceID,
		Kind:           models.OutboundMessage,
		AuthorLabel:    &label,
		FromEmail:      thread.inbox.Address(thread.domain.Name),
		FromName:       &thread.inbox.Name,
		ToAddresses:    db.NewJSON([]string{conversation.CustomerEmail}),
		CcAddresses:    db.NewJSON([]string{}),
		Subject:        payload.Subject,
		Text:           *payload.Text,
		Attachments:    db.NewJSON(append([]models.Attachment{}, files...)),
		MessageID:      &messageID,
	}
	if author != nil {
		stored.AuthorID = &author.ID
	}

	return stored, model.Create(ctx, &stored)
}

// fileNames stands in for the text of a reply that's only files.
func fileNames(files []models.Attachment) string {
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = file.Filename
	}

	return strings.Join(names, ", ")
}

// markAnsweredBy moves an open conversation to waiting on the customer, and gives it to the member who answered if
// nobody had it.
func markAnsweredBy(ctx context.Context, conversation *models.Conversation, inbox *models.Inbox, author *models.User, body string) error {
	status, assignee := conversation.Status, conversation.AssigneeID
	if inbox.ForSupport() && status == models.ConversationOpen {
		status = models.ConversationWaiting
	}
	if inbox.ForSupport() && assignee == nil {
		assignee = &author.ID
	}

	return model.Update(ctx, conversation, db.Values{
		"status":          status,
		"assignee_id":     assignee,
		"preview":         models.PreviewOf(body),
		"last_from_us":    true,
		"last_message_at": date.Now(ctx),
	})
}

// Note leaves a note only the team sees.
func Note(ctx context.Context, conversation *models.Conversation, user *models.User, body string) (models.ConversationMessage, error) {
	note := models.ConversationMessage{
		ConversationID: conversation.ID,
		WorkspaceID:    conversation.WorkspaceID,
		Kind:           models.NoteMessage,
		AuthorID:       &user.ID,
		AuthorLabel:    &user.Name,
		FromEmail:      user.Email,
		FromName:       &user.Name,
		ToAddresses:    db.NewJSON([]string{}),
		CcAddresses:    db.NewJSON([]string{}),
		Subject:        conversation.Subject,
		Text:           body,
		Attachments:    db.NewJSON([]models.Attachment{}),
	}

	return note, model.Create(ctx, &note)
}

// AutoReply is the inbox's automatic reply to a new conversation, at most once an hour per customer.
func AutoReply(ctx context.Context, conversation *models.Conversation, inbox *models.Inbox) error {
	if !inbox.ForSupport() || !inbox.AutoReply || inbox.AutoReplyText == nil {
		return nil
	}
	answeredLately, err := db.Table("conversation_messages").
		Join("conversations", "conversations.id", "=", "conversation_messages.conversation_id").
		WhereEq("conversations.inbox_id", inbox.ID).
		WhereEq("conversations.customer_email", conversation.CustomerEmail).
		WhereEq("conversation_messages.kind", models.OutboundMessage).
		WhereNull("conversation_messages.author_id").
		Where("conversation_messages.created_at", ">", date.Now(ctx).Add(-time.Hour)).
		Exists(ctx)
	if err != nil || answeredLately {
		return err
	}
	_, err = Reply(ctx, conversation, nil, withNumber(*inbox.AutoReplyText, conversation), nil)

	return err
}

func withNumber(text string, conversation *models.Conversation) string {
	return strings.ReplaceAll(text, "{{conversation.number}}", strconv.Itoa(int(conversation.Number)))
}

func threading(answered *models.ConversationMessage, automatic bool) [][2]string {
	var headers [][2]string
	if answered != nil && answered.MessageIDHeader != nil {
		id := "<" + *answered.MessageIDHeader + ">"
		references := id
		if answered.References != nil {
			earlier := strings.Fields(*answered.References)
			for i, reference := range earlier {
				earlier[i] = "<" + reference + ">"
			}
			references = strings.Join(append(earlier, id), " ")
		}
		headers = append(headers, [2]string{"In-Reply-To", id}, [2]string{"References", references})
	}
	if automatic {
		headers = append(headers, [2]string{"Auto-Submitted", "auto-replied"})
	}

	return headers
}

// ConversationChange changes any of status, priority, assignee or unread; the others stay as they are.
type ConversationChange struct {
	Status     *models.ConversationStatus `json:"status"`
	Priority   *models.Priority           `json:"priority"`
	AssigneeID *uuid.UUID                 `json:"assignee_id"`
	Unassign   bool                       `json:"unassign"`
	Unread     *bool                      `json:"unread"`
}

// ApplyConversationChange validates change against the conversation's inbox and applies it atomically.
func ApplyConversationChange(ctx context.Context, workspace *models.Workspace, conversation *models.Conversation, change ConversationChange) error {
	inbox := conversation.Inbox
	if inbox == nil {
		found, err := model.Find[models.Inbox](ctx, conversation.InboxID)
		if err != nil {
			return err
		}
		inbox = &found
	}
	if err := validateInboxChange(inbox, change); err != nil {
		return err
	}
	if err := validateAssignee(ctx, workspace.ID, change); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		return applyConversationChange(ctx, conversation, inbox, change)
	})
}

// ApplyConversationBatch validates change across every matching conversation and applies it in one transaction.
func ApplyConversationBatch(ctx context.Context, workspace *models.Workspace, ids []uuid.UUID, change ConversationChange) error {
	picked, err := model.Related[models.Conversation](workspace, "conversations").With("inbox").WhereIn("id", ids).Get(ctx)
	if err != nil {
		return err
	}
	if len(picked) == 0 {
		return nil
	}
	for i := range picked {
		if err := validateInboxChange(picked[i].Inbox, change); err != nil {
			return err
		}
	}
	if err := validateAssignee(ctx, workspace.ID, change); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		for i := range picked {
			if err := applyConversationChange(ctx, &picked[i], picked[i].Inbox, change); err != nil {
				return err
			}
		}

		return nil
	})
}

func validateInboxChange(inbox *models.Inbox, change ConversationChange) error {
	switch {
	case inbox.ForSupport():
		return nil
	case change.Status != nil && *change.Status == models.ConversationWaiting:
		return Invalid("status", "A shared inbox only keeps conversations open or archived.")
	case change.Priority != nil:
		return Invalid("priority", "Only support inboxes have priorities.")
	case change.AssigneeID != nil || change.Unassign:
		return Invalid("assignee_id", "Only support inboxes assign conversations.")
	}

	return nil
}

func validateAssignee(ctx context.Context, workspaceID uuid.UUID, change ConversationChange) error {
	if change.AssigneeID == nil || change.Unassign {
		return nil
	}
	role, err := models.RoleOf(ctx, workspaceID, *change.AssigneeID)
	if err != nil {
		return err
	}
	if role == "" {
		return Invalid("assignee_id", "Pick a member of this workspace.")
	}

	return nil
}

func applyConversationChange(ctx context.Context, conversation *models.Conversation, inbox *models.Inbox, change ConversationChange) error {
	closing := change.Status != nil && *change.Status == models.ConversationClosed && conversation.Status != models.ConversationClosed
	values := db.Values{}
	if change.Status != nil && (*change.Status != models.ConversationClosed || closing) {
		values["status"] = *change.Status
	}
	if change.Priority != nil {
		values["priority"] = *change.Priority
	}
	if change.Unread != nil {
		values["unread"] = *change.Unread
	}
	switch {
	case change.Unassign:
		values["assignee_id"] = nil
	case change.AssigneeID != nil:
		values["assignee_id"] = *change.AssigneeID
	}
	if len(values) > 0 {
		if err := model.Update(ctx, conversation, values); err != nil {
			return err
		}
	}
	if !closing || !inbox.ForSupport() || !inbox.CloseEmail || inbox.CloseEmailText == nil || strings.TrimSpace(*inbox.CloseEmailText) == "" {
		return nil
	}
	_, err := reply(ctx, conversation, nil, withNumber(*inbox.CloseEmailText, conversation), nil)

	return err
}

// MarkConversationRead marks the workspace's conversation read, as opening it does.
func MarkConversationRead(ctx context.Context, workspace *models.Workspace, id uuid.UUID) error {
	_, err := model.Related[models.Conversation](workspace, "conversations").
		WhereEq("id", id).
		WhereEq("unread", true).
		Update(ctx, db.Values{"unread": false})

	return err
}
