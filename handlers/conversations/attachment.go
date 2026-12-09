package conversations

import (
	"bytes"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/models"
	"app/services"
	"app/ses/inbound"
)

// Attachment reads an attachment back out of the original email in the account's bucket.
type Attachment struct{}

type Wanted struct {
	Message uuid.UUID `json:"message"`
	Index   int       `json:"index"`
}

func (f *Wanted) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Message, rule.Required), rule.Field(&f.Index, rule.Min(0)))
}

func (Attachment) Show(r *web.Request) *web.Response {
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
	wanted, err := r.Query[Wanted]()
	if err != nil {
		return web.Fail(err)
	}

	message, err := model.Related[models.ConversationMessage](&conversation, "messages").WhereEq("id", wanted.Message).First(r)
	if err != nil {
		return web.Fail(err)
	}
	inbox, err := model.Find[models.Inbox](r, conversation.InboxID)
	if err != nil {
		return web.Fail(err)
	}
	domain, err := model.Find[models.Identity](r, inbox.IdentityID)
	if err != nil {
		return web.Fail(err)
	}
	region, err := model.Find[models.ConnectionRegion](r, domain.ConnectionRegionID)
	if err != nil {
		return web.Fail(err)
	}
	if message.RawKey == nil || region.InboundBucket == nil {
		return web.Abort(http.StatusNotFound)
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}

	raw, err := driver.InboundObject(r, region.Target(), *region.InboundBucket, *message.RawKey)
	if err != nil {
		return web.Fail(err)
	}
	email, ok := inbound.Parse(raw)
	if !ok || wanted.Index >= len(email.Attachments) {
		return web.Abort(http.StatusNotFound)
	}
	part := email.Attachments[wanted.Index]

	return web.Attachment(part.Filename, bytes.NewReader(part.Body))
}
