package actions

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/email"
	"app/models"
	"app/services"
)

// WorkspaceMember is a member who can be assigned to a support conversation.
type WorkspaceMember struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func WorkspaceMembers(ctx context.Context, workspace *models.Workspace) ([]WorkspaceMember, error) {
	memberships, err := model.Related[models.Membership](workspace, "memberships").With("user").OrderBy("created_at").Get(ctx)
	members := make([]WorkspaceMember, len(memberships))
	for i, membership := range memberships {
		members[i] = WorkspaceMember{ID: membership.User.ID, Name: membership.User.Name}
	}

	return members, err
}

type ConversationContact struct {
	ID     uuid.UUID            `json:"id"`
	Email  string               `json:"email"`
	Name   *string              `json:"name"`
	Status models.ContactStatus `json:"status"`
	Since  time.Time            `json:"since"`
	Lists  []string             `json:"lists"`
}

type ConversationInbox struct {
	ID        uuid.UUID        `json:"id"`
	Name      string           `json:"name"`
	Kind      models.InboxKind `json:"kind"`
	Address   string           `json:"address"`
	Signature *string          `json:"signature"`
}

// ConversationPane is everything the inbox shows of an open conversation: its messages, who wrote in and what else they got.
type ConversationPane struct {
	Conversation models.Conversation                `json:"conversation"`
	Inbox        ConversationInbox                  `json:"inbox"`
	Messages     []models.ConversationMessage       `json:"messages"`
	Deliveries   map[uuid.UUID]models.ReplyDelivery `json:"deliveries"`
	Contact      *ConversationContact               `json:"contact"`
	Sent         []models.SentEmail                 `json:"sent"`
	Previous     []models.Conversation              `json:"previous"`
	SavedReplies []models.SavedReply                `json:"saved_replies"`
}

// OpenConversationPane loads the workspace's conversation for the inbox reading pane, or nil when it isn't found.
func OpenConversationPane(ctx context.Context, workspace *models.Workspace, id uuid.UUID) (*ConversationPane, error) {
	conversation, err := model.Related[models.Conversation](workspace, "conversations").
		With("assignee", "inbox.identity").
		WhereEq("id", id).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	inbox := conversation.Inbox
	conversation.Inbox = nil

	messages, err := model.Related[models.ConversationMessage](&conversation, "messages").OrderBy("created_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	deliveries, err := models.DeliveriesOf(ctx, messages)
	if err != nil {
		return nil, err
	}
	previous, err := model.Query[models.Conversation]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("customer_email", conversation.CustomerEmail).
		WhereNe("id", conversation.ID).
		OrderByDesc("last_message_at").
		Limit(5).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	known, err := conversationContact(ctx, &conversation)
	if err != nil {
		return nil, err
	}
	sent, err := models.SentTo(ctx, workspace.ID, conversation.CustomerEmail)
	if err != nil {
		return nil, err
	}
	savedReplies, err := model.Related[models.SavedReply](workspace, "saved_replies").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	return &ConversationPane{
		Conversation: conversation,
		Inbox: ConversationInbox{
			ID:        inbox.ID,
			Name:      inbox.Name,
			Kind:      inbox.Kind,
			Address:   inbox.Address(inbox.Identity.Name),
			Signature: inbox.Signature,
		},
		Messages:     messages,
		Deliveries:   deliveries,
		Contact:      known,
		Sent:         sent,
		Previous:     previous,
		SavedReplies: savedReplies,
	}, nil
}

func conversationContact(ctx context.Context, conversation *models.Conversation) (*ConversationContact, error) {
	if conversation.ContactID == nil {
		return nil, nil
	}
	found, err := model.Query[models.Contact]().With("lists").WhereEq("id", *conversation.ContactID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	lists := make([]string, len(found.Lists))
	for i, list := range found.Lists {
		lists[i] = list.Name
	}

	return &ConversationContact{
		ID:     found.ID,
		Email:  found.Email,
		Name:   found.Name,
		Status: found.Status,
		Since:  found.CreatedAt,
		Lists:  lists,
	}, nil
}

type ConversationAttachment struct {
	Filename    string
	ContentType string
	Body        []byte
}

// FetchConversationAttachment reads one attachment back out of the original inbound email in S3.
func FetchConversationAttachment(ctx context.Context, conversation *models.Conversation, messageID uuid.UUID, index int) (*ConversationAttachment, error) {
	message, err := model.Related[models.ConversationMessage](conversation, "messages").WhereEq("id", messageID).First(ctx)
	if err != nil {
		return nil, err
	}
	loaded := *conversation
	if err := model.Load(ctx, &loaded, "inbox.identity.connection_region"); err != nil {
		return nil, err
	}
	region := loaded.Inbox.Identity.ConnectionRegion
	if message.RawKey == nil || region.InboundBucket == nil {
		return nil, &web.Error{Status: http.StatusNotFound}
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	raw, err := driver.InboundObject(ctx, region.Target(), *region.InboundBucket, *message.RawKey)
	if err != nil {
		return nil, err
	}
	parsed, ok := email.Parse(raw)
	if !ok || index < 0 || index >= len(parsed.Attachments) {
		return nil, &web.Error{Status: http.StatusNotFound}
	}
	part := parsed.Attachments[index]

	return &ConversationAttachment{Filename: part.Filename, ContentType: part.ContentType, Body: part.Body}, nil
}
