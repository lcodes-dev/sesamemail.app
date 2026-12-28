package conversations

import (
	"bytes"
	"errors"
	"io"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
)

// shownTypes are the images a message can show in place. SVG isn't one: it can carry scripts.
var shownTypes = []string{"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp", "image/avif"}

// Attachment downloads a file of a message, or shows an image the message has in its text.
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
	if errors.Is(err, actions.ErrAttachmentGone) {
		inertia.Flash(r, "toast", "This file is no longer available.")
		return web.Back()
	}
	if err != nil {
		return web.Fail(err)
	}
	if attachment.Inline && slices.Contains(shownTypes, attachment.ContentType) {
		return web.Stream(func(w io.Writer) error {
			_, err := w.Write(attachment.Body)
			return err
		}).WithHeader("Content-Type", attachment.ContentType).WithHeader("X-Content-Type-Options", "nosniff").
			WithHeader("Cache-Control", "private, max-age=86400")
	}

	return web.Attachment(attachment.Filename, bytes.NewReader(attachment.Body))
}
