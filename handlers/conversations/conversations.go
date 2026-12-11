// Package conversations opens a conversation, answers it, and changes its status, priority or assignee.
package conversations

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
	"app/webhooks"
)

// Change changes any of status, priority, assignee or unread; the others stay as they are.
type Change struct {
	Status     *models.ConversationStatus `json:"status"`
	Priority   *models.Priority           `json:"priority"`
	AssigneeID *uuid.UUID                 `json:"assignee_id"`
	Unassign   bool                       `json:"unassign"`
	Unread     *bool                      `json:"unread"`
}

var (
	KnownStatus   = rule.In(models.ConversationOpen, models.ConversationWaiting, models.ConversationClosed, models.ConversationSpam)
	KnownPriority = rule.In(models.NoPriority, models.LowPriority, models.MediumPriority, models.HighPriority, models.Urgent)
)

func (f *Change) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, KnownStatus), rule.Field(&f.Priority, KnownPriority))
}

// Refused refuses what the inbox doesn't have, since a shared inbox keeps conversations open or archived and
// nothing more, and an assignee from outside the workspace.
func (f *Change) Refused(ctx context.Context, workspaceID uuid.UUID, inbox *models.Inbox) (*web.Response, error) {
	switch {
	case inbox.ForSupport():
	case f.Status != nil && *f.Status == models.ConversationWaiting:
		return web.Invalid("status", "A shared inbox only keeps conversations open or archived."), nil
	case f.Priority != nil:
		return web.Invalid("priority", "Only support inboxes have priorities."), nil
	case f.AssigneeID != nil || f.Unassign:
		return web.Invalid("assignee_id", "Only support inboxes assign conversations."), nil
	}
	if f.AssigneeID != nil && !f.Unassign {
		role, err := models.RoleOf(ctx, workspaceID, *f.AssigneeID)
		if err != nil {
			return nil, err
		}
		if role == "" {
			return web.Abort(http.StatusUnprocessableEntity), nil
		}
	}

	return nil, nil
}

// Apply makes the change and tells the workspace's webhooks.
func (f *Change) Apply(ctx context.Context, workspace *models.Workspace, conversation *models.Conversation) error {
	values := db.Values{}
	if f.Status != nil && *f.Status == models.ConversationClosed {
		if err := actions.Close(ctx, conversation); err != nil {
			return err
		}
	} else if f.Status != nil {
		values["status"] = *f.Status
	}
	if f.Priority != nil {
		values["priority"] = *f.Priority
	}
	if f.Unread != nil {
		values["unread"] = *f.Unread
	}
	switch {
	case f.Unassign:
		values["assignee_id"] = nil
	case f.AssigneeID != nil:
		values["assignee_id"] = *f.AssigneeID
	}
	if len(values) > 0 {
		if err := model.Update(ctx, conversation, values); err != nil {
			return err
		}
	}

	return webhooks.Notify(ctx, workspace, "conversation.updated", nil, conversation.WebhookData())
}

type Member struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type contact struct {
	ID     uuid.UUID            `json:"id"`
	Email  string               `json:"email"`
	Name   *string              `json:"name"`
	Status models.ContactStatus `json:"status"`
	Since  time.Time            `json:"since"`
	Lists  []string             `json:"lists"`
}

type paneInbox struct {
	ID        uuid.UUID        `json:"id"`
	Name      string           `json:"name"`
	Kind      models.InboxKind `json:"kind"`
	Address   string           `json:"address"`
	Signature *string          `json:"signature"`
}

// Pane is everything the inbox shows of an open conversation: its messages, who wrote in and what else they got.
type Pane struct {
	Conversation models.Conversation                `json:"conversation"`
	Inbox        paneInbox                          `json:"inbox"`
	Messages     []models.ConversationMessage       `json:"messages"`
	Deliveries   map[uuid.UUID]models.ReplyDelivery `json:"deliveries"`
	Contact      *contact                           `json:"contact"`
	Sent         []models.SentEmail                 `json:"sent"`
	Previous     []models.Conversation              `json:"previous"`
	SavedReplies []models.SavedReply                `json:"saved_replies"`
}

// MarkRead marks the workspace's conversation read, as opening it does.
func MarkRead(ctx context.Context, workspace *models.Workspace, id uuid.UUID) error {
	_, err := model.Related[models.Conversation](workspace, "conversations").WhereEq("id", id).WhereEq("unread", true).
		Update(ctx, db.Values{"unread": false})

	return err
}

// Open is the workspace's conversation for the inbox's reading pane, or nil when it isn't there.
func Open(ctx context.Context, workspace *models.Workspace, id uuid.UUID) (*Pane, error) {
	conversation, err := model.Related[models.Conversation](workspace, "conversations").With("assignee").WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	inbox, err := model.Query[models.Inbox]().With("identity").WhereEq("id", conversation.InboxID).First(ctx)
	if err != nil {
		return nil, err
	}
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
	known, err := contactOf(ctx, &conversation)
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

	return &Pane{
		Conversation: conversation,
		Inbox:        paneInbox{inbox.ID, inbox.Name, inbox.Kind, inbox.Address(inbox.Identity.Name), inbox.Signature},
		Messages:     messages,
		Deliveries:   deliveries,
		Contact:      known,
		Sent:         sent,
		Previous:     previous,
		SavedReplies: savedReplies,
	}, nil
}

// Members are who a support conversation can be assigned to.
func Members(ctx context.Context, workspace *models.Workspace) ([]Member, error) {
	memberships, err := model.Related[models.Membership](workspace, "memberships").With("user").OrderBy("created_at").Get(ctx)
	members := make([]Member, len(memberships))
	for i, membership := range memberships {
		members[i] = Member{membership.User.ID, membership.User.Name}
	}

	return members, err
}

// Show opens the conversation in the inbox it's in.
func Show(r *web.Request) *web.Response {
	workspace, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	inbox, err := model.Find[models.Inbox](r, conversation.InboxID)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(InboxURL(&workspace, &inbox, &conversation))
}

// InboxURL is the conversation open in its inbox, in the section that lists it.
func InboxURL(workspace *models.Workspace, inbox *models.Inbox, conversation *models.Conversation) string {
	view := string(conversation.Status)
	if !inbox.ForSupport() && (conversation.Status == models.ConversationOpen || conversation.Status == models.ConversationWaiting) {
		view = "all"
	}

	return "/w/" + workspace.Slug + "/inboxes?" + url.Values{
		"inbox":        {inbox.ID.String()},
		"view":         {view},
		"conversation": {conversation.ID.String()},
	}.Encode()
}

func Update(r *web.Request) *web.Response {
	workspace, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var form Change
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	inbox, err := model.Find[models.Inbox](r, conversation.InboxID)
	if err != nil {
		return web.Fail(err)
	}
	if refused, err := form.Refused(r, workspace.ID, &inbox); refused != nil || err != nil {
		return cmp.Or(refused, web.Fail(err))
	}

	if err := form.Apply(r, &workspace, &conversation); err != nil {
		return web.Fail(err)
	}
	// Staying on the conversation would mark it read again.
	if form.Unread != nil && *form.Unread {
		return web.Redirect("/w/" + workspace.Slug + "/inboxes?" + url.Values{"inbox": {inbox.ID.String()}}.Encode())
	}

	return web.Back()
}

// fromRoute is the conversation the route names, for a member who may work it.
func fromRoute(r *web.Request) (models.Workspace, models.Conversation, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Conversation{}, err
	}
	conversation, err := model.Related[models.Conversation](&workspace, "conversations").FromRoute(r, "conversation")
	if err != nil {
		return workspace, conversation, err
	}

	return workspace, conversation, auth.Authorize(r, models.WorkConversations(&workspace))
}

// contactOf is who wrote in, as the audience knows them.
func contactOf(ctx context.Context, conversation *models.Conversation) (*contact, error) {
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

	return &contact{found.ID, found.Email, found.Name, found.Status, found.CreatedAt, lists}, nil
}
