package sends

import (
	"cmp"
	"encoding/base64"
	"mime"
	"net/http"
	"path"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/email"
	"app/models"
)

type SendEmail struct {
	From      string         `json:"from"`
	To        []string       `json:"to" transform:"lowercase"`
	Cc        []string       `json:"cc" transform:"lowercase"`
	Bcc       []string       `json:"bcc" transform:"lowercase"`
	ReplyTo   []string       `json:"reply_to"`
	Subject   *string        `json:"subject"`
	HTML      *string        `json:"html"`
	Text      *string        `json:"text"`
	Template  *string        `json:"template"`
	Data      map[string]any `json:"data"`
	ClientRef *string        `json:"client_ref"`
	Region    string         `json:"region"`
	// Attachments carry their content in base64, which counts toward the size of the send.
	Attachments []Attachment `json:"attachments"`
}

type Attachment struct {
	Filename    string `json:"filename"`
	Content     string `json:"content"`
	ContentType string `json:"content_type"`
}

func (f *Attachment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Filename, rule.Required, rule.Max(255)),
		rule.Field(&f.Content, rule.Required),
		rule.Field(&f.ContentType, rule.Max(127)),
	)
}

func (f *SendEmail) Rules() validation.Rules {
	address := rule.Each(rule.Email, rule.Max(254))

	return validation.For(f,
		rule.Field(&f.From, rule.Required, rule.Max(320)),
		rule.Field(&f.To, rule.Required, address),
		rule.Field(&f.Cc, address),
		rule.Field(&f.Bcc, address),
		rule.Field(&f.ReplyTo, address),
		rule.Field(&f.Subject, rule.When(f.Template == nil, rule.Required), rule.Max(998)),
		rule.Field(&f.Template, rule.Max(255)),
		rule.Field(&f.ClientRef, rule.Max(255)),
		rule.Field(&f.Region, rule.Max(32)),
		rule.Field(&f.Attachments, rule.Max(20)),
	)
}

func Store(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	form, err := r.Validate[SendEmail]()
	if err != nil {
		return web.Fail(err)
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if len(idempotencyKey) > 255 {
		return web.Fail(invalid("The Idempotency-Key header can be at most 255 characters."))
	}

	workspace, err := model.Find[models.Workspace](r, key.WorkspaceID)
	if err != nil {
		return web.Fail(err)
	}
	subject, html, text := "", form.HTML, form.Text
	switch {
	case form.Template == nil:
		subject = *form.Subject
	case form.Subject != nil || form.HTML != nil || form.Text != nil:
		return web.Fail(invalid("Send a template or a subject and body, not both."))
	default:
		rendered, err := actions.RenderApprovedTemplate(r, &workspace, *form.Template, form.Data)
		if err != nil {
			return web.Fail(err)
		}
		subject, html, text = rendered.Subject, &rendered.HTML, rendered.Text
	}

	files := make([]models.File, len(form.Attachments))
	for i, attachment := range form.Attachments {
		content, err := base64.StdEncoding.DecodeString(attachment.Content)
		if err != nil {
			return web.Fail(invalid("The content of " + attachment.Filename + " isn't valid base64."))
		}
		if refused := email.RefusedType(attachment.Filename); refused != "" {
			return web.Fail(invalid("Email providers refuse ." + refused + " files, so " + attachment.Filename + " can't be sent."))
		}
		files[i] = models.File{Filename: attachment.Filename, Content: content, ContentType: attachment.ContentType}
		if files[i].ContentType == "" {
			files[i].ContentType = cmp.Or(mime.TypeByExtension(path.Ext(attachment.Filename)), "application/octet-stream")
		}
	}

	outgoing := actions.Outgoing{
		Payload: models.Payload{
			From:    form.From,
			To:      form.To,
			Cc:      form.Cc,
			Bcc:     form.Bcc,
			ReplyTo: form.ReplyTo,
			Subject: subject,
			HTML:    html,
			Text:    text,
			Files:   files,
		},
		Region:    form.Region,
		ClientRef: form.ClientRef,
	}
	message, created, err := actions.Admit(r, &workspace, actions.KeySend(key), outgoing, idempotencyKey)
	if err != nil {
		return web.Fail(err)
	}

	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}

	return web.JSON(map[string]any{"id": message.ID, "state": message.State}).WithStatus(status)
}

func invalid(message string) error {
	return &actions.SendError{Status: http.StatusUnprocessableEntity, Code: "validation", Message: message}
}
