// Package conversations opens a conversation, answers it, and changes its status, priority or assignee.
package conversations

import (
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
)

// Change changes any of status, priority, assignee or unread; the others stay as they are.
type Change struct {
	actions.ConversationChange
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.In(models.ConversationOpen, models.ConversationWaiting, models.ConversationClosed, models.ConversationSpam)),
		rule.Field(&f.Priority, rule.In(models.NoPriority, models.LowPriority, models.MediumPriority, models.HighPriority, models.Urgent)),
	)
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

	if err := actions.ApplyConversationChange(r, &workspace, &conversation, form.ConversationChange); err != nil {
		return web.Fail(err)
	}
	// Staying on the conversation would mark it read again.
	if form.Unread != nil && *form.Unread {
		return web.RedirectRoute("inboxes.index", "workspace", &workspace).WithQuery(url.Values{
			"inbox": {conversation.InboxID.String()},
		})
	}

	return web.Back()
}

// fromRoute is the conversation the route names, for a member who may work it.
func fromRoute(r *web.Request) (models.Workspace, models.Conversation, error) {
	workspace := access.Workspace(r)
	conversation, err := model.Related[models.Conversation](&workspace, "conversations").FromRoute(r, "conversation")
	if err != nil {
		return workspace, conversation, err
	}

	return workspace, conversation, auth.Authorize(r, models.WorkConversations(&workspace))
}
