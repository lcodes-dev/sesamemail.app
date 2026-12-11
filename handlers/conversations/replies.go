package conversations

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/webhooks"
)

// Replies sends the customer a reply.
type Replies struct{}

type Reply struct {
	Body string `json:"body"`
	// Close closes, or for a shared inbox archives, the conversation once the reply is sent.
	Close bool `json:"close"`
}

func (f *Reply) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(100_000)))
}

func (Replies) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	conversation, err := model.Related[models.Conversation](&workspace, "conversations").FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.WorkConversations(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form Reply
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	if _, err := actions.Reply(r, &conversation, models.CurrentUser(r), form.Body); err != nil {
		if refused, ok := errors.AsType[*actions.SendError](err); ok {
			return web.Invalid("body", "Not sent: "+refused.Message)
		}
		return web.Fail(err)
	}
	if form.Close {
		// The reply is the last word, so no closing email follows it.
		if err := model.Update(r, &conversation, db.Values{"status": models.ConversationClosed}); err != nil {
			return web.Fail(err)
		}
		if err := webhooks.Notify(r, &workspace, "conversation.updated", nil, conversation.WebhookData()); err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}
