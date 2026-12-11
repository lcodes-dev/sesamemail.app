package actions

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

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
	var stored models.ConversationMessage
	inbox, err := model.Find[models.Inbox](ctx, conversation.InboxID)
	if err != nil {
		return stored, err
	}
	domain, err := model.Find[models.Identity](ctx, inbox.IdentityID)
	if err != nil {
		return stored, err
	}
	workspace, err := model.Find[models.Workspace](ctx, conversation.WorkspaceID)
	if err != nil {
		return stored, err
	}
	answered, err := model.Related[models.ConversationMessage](conversation, "messages").
		WhereEq("kind", models.InboundMessage).OrderByDesc("created_at").First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return stored, err
	}
	var latest *models.ConversationMessage
	if err == nil {
		latest = &answered
	}

	address := inbox.Address(domain.Name)
	token, err := models.SignedConversationToken(ctx, &inbox, conversation.Number)
	if err != nil {
		return stored, err
	}
	text := body
	if author != nil && inbox.Signature != nil && strings.TrimSpace(*inbox.Signature) != "" {
		text = body + "\n\n" + *inbox.Signature
	}
	subject := conversation.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}
	message, _, err := Admit(ctx, &workspace, InboxSend, Outgoing{
		Payload: models.Payload{
			From:    inbox.Name + " <" + address + ">",
			To:      []string{conversation.CustomerEmail},
			ReplyTo: []string{models.ReplyAddress(&inbox, domain.Name, token)},
			Subject: subject,
			Text:    &text,
			Headers: threading(latest, author == nil),
		},
		Region: domain.Region,
	}, "")
	if err != nil {
		return stored, err
	}

	label := "Automatic reply"
	if author != nil {
		label = author.Name
	}
	stored = models.ConversationMessage{
		ConversationID: conversation.ID,
		WorkspaceID:    conversation.WorkspaceID,
		Kind:           models.OutboundMessage,
		AuthorLabel:    &label,
		FromEmail:      address,
		FromName:       &inbox.Name,
		ToAddresses:    db.NewJSON([]string{conversation.CustomerEmail}),
		CcAddresses:    db.NewJSON([]string{}),
		Subject:        subject,
		Text:           text,
		Attachments:    db.NewJSON([]models.Attachment{}),
		MessageID:      &message.ID,
	}
	if author != nil {
		stored.AuthorID = &author.ID
	}
	if err := model.Create(ctx, &stored); err != nil || author == nil {
		return stored, err
	}

	status, assignee := conversation.Status, conversation.AssigneeID
	if status == models.ConversationOpen {
		status = models.ConversationWaiting
	}
	if assignee == nil {
		assignee = &author.ID
	}

	return stored, model.Update(ctx, conversation, db.Values{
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
	if !inbox.AutoReply || inbox.AutoReplyText == nil {
		return nil
	}
	answeredLately, err := db.Select[bool](ctx, `
		select exists (
			select 1 from conversation_messages
			join conversations on conversations.id = conversation_messages.conversation_id
			where conversations.inbox_id = ? and conversations.customer_email = ?
			  and conversation_messages.kind = 'outbound' and conversation_messages.author_id is null
			  and conversation_messages.created_at > ?)`,
		inbox.ID, conversation.CustomerEmail, date.Now(ctx).Add(-time.Hour))
	if err != nil || answeredLately[0] {
		return err
	}
	body := strings.ReplaceAll(*inbox.AutoReplyText, "{{conversation.number}}", strconv.Itoa(int(conversation.Number)))
	_, err = Reply(ctx, conversation, nil, body)

	return err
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
