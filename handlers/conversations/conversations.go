// Package conversations opens a conversation, answers it, and changes its status, priority or assignee.
package conversations

import (
	"errors"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
)

// Change changes any of status, priority, assignee or unread; the others stay as they are.
type Change struct {
	actions.ConversationChange
	AllowSender *bool `json:"allow_sender"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, models.KnownStatus),
		rule.Field(&f.Priority, models.KnownPriority),
	)
}

type Compose struct {
	InboxID     uuid.UUID     `json:"inbox_id"`
	To          string        `json:"to" transform:"lowercase"`
	Subject     string        `json:"subject"`
	Body        string        `json:"body"`
	Attachments []*web.Upload `json:"attachments"`
}

func (f *Compose) Rules(r *web.Request) (validation.Rules, error) {
	workspace := access.Workspace(r)
	ourInboxes := model.Exists[models.Inbox]().Where("workspace_id", workspace.ID)

	return validation.For(f,
		rule.Field(&f.InboxID, rule.Required, rule.Message(ourInboxes, "Pick one of this workspace's inboxes.")),
		rule.Field(&f.To, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Subject, rule.Required, rule.Max(998)),
		rule.Field(&f.Body, rule.When(len(f.Attachments) == 0, rule.Required), rule.Max(100_000)),
	), nil
}

// Store sends a new email through an inbox, opening the conversation it starts.
func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[Compose]()
	if err != nil {
		return web.Fail(err)
	}
	inbox, err := model.Related[models.Inbox](&workspace, "inboxes").WhereEq("id", form.InboxID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	files, err := actions.StoreAttachments(r, workspace.ID, form.Attachments)
	if err != nil {
		return web.Fail(err)
	}
	conversation, err := actions.ComposeConversation(r, &workspace, &inbox, models.CurrentUser(r), form.To, form.Subject, form.Body, files)
	if err != nil {
		actions.DeleteAttachments(r, files)
		if refused, ok := errors.AsType[*actions.SendError](err); ok {
			return web.Invalid("body", "Not sent: "+refused.Message)
		}
		return web.Fail(err)
	}

	return web.RedirectRoute("conversations.show", "workspace", &workspace, "conversation", &conversation)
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

	view := string(conversation.Status)
	if !inbox.ForSupport() && (conversation.Status == models.ConversationOpen || conversation.Status == models.ConversationWaiting) {
		view = "all"
	}

	return web.RedirectRoute("inboxes.index", "workspace", &workspace).WithQuery(url.Values{
		"inbox":        {inbox.ID.String()},
		"view":         {view},
		"conversation": {conversation.ID.String()},
	})
}

func Update(r *web.Request) *web.Response {
	workspace, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}

	wasSpam := conversation.Status == models.ConversationSpam
	if err := actions.ApplyConversationChange(r, &workspace, &conversation, form.ConversationChange); err != nil {
		return web.Fail(err)
	}
	if wasSpam && form.Status != nil && *form.Status == models.ConversationOpen && (form.AllowSender == nil || *form.AllowSender) {
		if err := actions.AllowSender(r, workspace.ID, conversation.CustomerEmail, models.CurrentUser(r).ID); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Moved to inbox and allowed "+conversation.CustomerEmail+".")
	}
	// Staying on the conversation would mark it read again.
	if form.Unread != nil && *form.Unread {
		return web.RedirectRoute("inboxes.index", "workspace", &workspace).WithQuery(url.Values{
			"inbox": {conversation.InboxID.String()},
		})
	}

	return web.Back()
}

// fromRoute is the conversation the route names.
func fromRoute(r *web.Request) (models.Workspace, models.Conversation, error) {
	workspace := access.Workspace(r)
	conversation, err := model.Related[models.Conversation](&workspace, "conversations").FromRoute(r, "conversation")

	return workspace, conversation, err
}
