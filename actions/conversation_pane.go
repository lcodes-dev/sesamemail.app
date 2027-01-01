package actions

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/email"
	"app/models"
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

// ConversationDraftView is the shared draft shown in the reply composer.
type ConversationDraftView struct {
	Body       string    `json:"body"`
	AuthorName string    `json:"author_name"`
	Source     string    `json:"source"`
	UpdatedAt  time.Time `json:"updated_at"`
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
	Draft        *ConversationDraftView             `json:"draft"`
	// RefusedTypes are the file extensions email providers refuse, for the composer to say so before sending.
	RefusedTypes []string `json:"refused_types"`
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
	var draft *ConversationDraftView
	foundDraft, err := model.Query[models.ConversationDraft]().With("author").WhereEq("conversation_id", conversation.ID).First(ctx)
	if err == nil {
		authorName := ""
		if foundDraft.Author != nil {
			authorName = foundDraft.Author.Name
		}
		draft = &ConversationDraftView{
			Body: foundDraft.Body, AuthorName: authorName, Source: foundDraft.Source, UpdatedAt: foundDraft.UpdatedAt,
		}
	} else if !db.IsNotFound(err) {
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
		Draft:        draft,
		RefusedTypes: email.RefusedTypes,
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
