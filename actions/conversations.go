package actions

import (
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
func Reply(ctx context.Context, conversation *models.Conversation, author *models.User, body string) (stored models.ConversationMessage, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		stored, err = reply(ctx, conversation, author, body)

		return err
	})

	return stored, err
}

func reply(ctx context.Context, conversation *models.Conversation, author *models.User, body string) (models.ConversationMessage, error) {
	thread, err := loadReplyThread(ctx, conversation)
	if err != nil {
		return models.ConversationMessage{}, err
	}
	text := body
	if author != nil && thread.inbox.Signature != nil && strings.TrimSpace(*thread.inbox.Signature) != "" {
		text = body + "\n\n" + *thread.inbox.Signature
	}
	payload, err := composeReply(ctx, conversation, &thread, text, author == nil)
	if err != nil {
		return models.ConversationMessage{}, err
	}
	message, _, err := Admit(ctx, &thread.workspace, InboxSend, Outgoing{Payload: payload, Region: thread.domain.Region}, "")
	if err != nil {
		return models.ConversationMessage{}, err
	}
	stored, err := storeReplyCopy(ctx, conversation, &thread, author, payload, message.ID)
	if err != nil || author == nil {
		return stored, err
	}

	return stored, markAnsweredBy(ctx, conversation, &thread.inbox, author, body)
}

// RetryReply sends a reply that failed again, as written, and points the conversation's copy at the new send.
func RetryReply(ctx context.Context, conversation *models.Conversation, reply *models.ConversationMessage) error {
	thread, err := loadReplyThread(ctx, conversation)
	if err != nil {
		return err
	}
	payload, err := composeReply(ctx, conversation, &thread, reply.Text, reply.AuthorID == nil)
	if err != nil {
		return err
	}
	message, _, err := Admit(ctx, &thread.workspace, InboxSend, Outgoing{Payload: payload, Region: thread.domain.Region}, "")
	if err != nil {
		return err
	}

	return model.Update(ctx, reply, db.Values{"message_id": message.ID})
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
	var thread replyThread
	var err error
	if thread.inbox, err = model.Find[models.Inbox](ctx, conversation.InboxID); err != nil {
		return thread, err
	}
	if thread.domain, err = model.Find[models.Identity](ctx, thread.inbox.IdentityID); err != nil {
		return thread, err
	}
	if thread.workspace, err = model.Find[models.Workspace](ctx, conversation.WorkspaceID); err != nil {
		return thread, err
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
func composeReply(ctx context.Context, conversation *models.Conversation, thread *replyThread, text string, automatic bool) (models.Payload, error) {
	token, err := models.SignedConversationToken(ctx, &thread.inbox, conversation.Number)
	if err != nil {
		return models.Payload{}, err
	}
	replyTo, err := models.ReplyAddress(ctx, &thread.inbox, &thread.domain, token)
	if err != nil {
		return models.Payload{}, err
	}
	subject := conversation.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}

	return models.Payload{
		From:    thread.inbox.Name + " <" + thread.inbox.Address(thread.domain.Name) + ">",
		To:      []string{conversation.CustomerEmail},
		ReplyTo: []string{replyTo},
		Subject: subject,
		Text:    &text,
		Headers: threading(thread.latestInbound, automatic),
	}, nil
}

// storeReplyCopy is the conversation's copy of the reply, linked to the message that sends it.
func storeReplyCopy(ctx context.Context, conversation *models.Conversation, thread *replyThread, author *models.User, payload models.Payload, messageID uuid.UUID) (models.ConversationMessage, error) {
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
		Attachments:    db.NewJSON([]models.Attachment{}),
		MessageID:      &messageID,
	}
	if author != nil {
		stored.AuthorID = &author.ID
	}

	return stored, model.Create(ctx, &stored)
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
	_, err = Reply(ctx, conversation, nil, withNumber(*inbox.AutoReplyText, conversation))

	return err
}

// Close closes the conversation and, if the inbox says so, tells the customer. Closing one already closed sends
// nothing again.
func Close(ctx context.Context, conversation *models.Conversation) error {
	if conversation.Status == models.ConversationClosed {
		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, conversation, db.Values{"status": models.ConversationClosed}); err != nil {
			return err
		}
		inbox, err := model.Find[models.Inbox](ctx, conversation.InboxID)
		if err != nil || !inbox.ForSupport() || !inbox.CloseEmail || inbox.CloseEmailText == nil || strings.TrimSpace(*inbox.CloseEmailText) == "" {
			return err
		}
		_, err = reply(ctx, conversation, nil, withNumber(*inbox.CloseEmailText, conversation))

		return err
	})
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
