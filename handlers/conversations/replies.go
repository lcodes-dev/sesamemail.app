package conversations

import (
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Replies sends the customer a reply.
type Replies struct{}

type Reply struct {
	Body string `json:"body"`
	// Close closes, or for a shared inbox archives, the conversation once the reply is sent.
	Close       bool          `json:"close"`
	Attachments []*web.Upload `json:"attachments"`
}

func (f *Reply) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.When(len(f.Attachments) == 0, rule.Required), rule.Max(100_000)))
}

func (Replies) Store(r *web.Request) *web.Response {
	_, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Reply]()
	if err != nil {
		return web.Fail(err)
	}

	files, err := actions.StoreAttachments(r, conversation.WorkspaceID, form.Attachments)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.Reply(r, &conversation, models.CurrentUser(r), form.Body, files); err != nil {
		actions.DeleteAttachments(r, files)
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
	}

	return web.Back()
}
