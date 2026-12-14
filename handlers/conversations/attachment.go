package conversations

import (
	"bytes"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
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
	_, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	wanted, err := r.Query[Wanted]()
	if err != nil {
		return web.Fail(err)
	}

	attachment, err := actions.FetchConversationAttachment(r, &conversation, wanted.Message, wanted.Index)
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment(attachment.Filename, bytes.NewReader(attachment.Body))
}
