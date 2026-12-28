package sends

import (
	"cmp"
	"context"
	"encoding/base64"
	"mime"
	"net/http"
	"path"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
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
	// SendAt is when to send it, up to 30 days ahead. Without it the email goes out right away.
	SendAt *time.Time `json:"send_at"`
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
	form, err := r.Validate[SendEmail]()
	if err != nil {
		return web.Fail(err)
	}
	idempotencyKey, err := idempotencyKeyOf(r)
	if err != nil {
		return web.Fail(err)
	}
	workspace := access.Workspace(r)
	message, created, err := send(r, &workspace, r.User[models.ApiKey](), &form, idempotencyKey)
	if err != nil {
		return web.Fail(err)
	}
	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}

	return web.JSON(queued{ID: message.ID, State: message.State}).WithStatus(status)
}

// queued is a message Sesame took on.
type queued struct {
	ID    uuid.UUID           `json:"id"`
	State models.MessageState `json:"state"`
}

func idempotencyKeyOf(r *web.Request) (string, error) {
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 255 {
		return "", invalid("The Idempotency-Key header can be at most 255 characters.")
	}

	return key, nil
}

func send(ctx context.Context, workspace *models.Workspace, key *models.ApiKey, form *SendEmail, idempotencyKey string) (models.Message, bool, error) {
	content, err := contentOf(ctx, workspace, form)
	if err != nil {
		return models.Message{}, false, err
	}
	files, err := filesOf(form.Attachments)
	if err != nil {
		return models.Message{}, false, err
	}

	return actions.Admit(ctx, workspace, actions.KeySend(key), actions.Outgoing{
		Payload: models.Payload{
			From:    form.From,
			To:      form.To,
			Cc:      form.Cc,
			Bcc:     form.Bcc,
			ReplyTo: form.ReplyTo,
			Subject: content.Subject,
			HTML:    content.HTML,
			Text:    content.Text,
			Files:   files,
		},
		Region:    form.Region,
		ClientRef: form.ClientRef,
		SendAt:    form.SendAt,
	}, idempotencyKey)
}

type content struct {
	Subject    string
	HTML, Text *string
}

// contentOf is what the email says: what the request carries, or the template it names.
func contentOf(ctx context.Context, workspace *models.Workspace, form *SendEmail) (content, error) {
	switch {
	case form.Template == nil:
		return content{Subject: *form.Subject, HTML: form.HTML, Text: form.Text}, nil
	case form.Subject != nil || form.HTML != nil || form.Text != nil:
		return content{}, invalid("Send a template or a subject and body, not both.")
	}
	rendered, err := actions.RenderApprovedTemplate(ctx, workspace, *form.Template, form.Data)
	if err != nil {
		return content{}, err
	}

	return content{Subject: rendered.Subject, HTML: &rendered.HTML, Text: rendered.Text}, nil
}

func filesOf(attachments []Attachment) ([]models.File, error) {
	files := make([]models.File, len(attachments))
	for i, attachment := range attachments {
		body, err := base64.StdEncoding.DecodeString(attachment.Content)
		if err != nil {
			return nil, invalid("The content of " + attachment.Filename + " isn't valid base64.")
		}
		if refused := email.RefusedType(attachment.Filename); refused != "" {
			return nil, invalid("Email providers refuse ." + refused + " files, so " + attachment.Filename + " can't be sent.")
		}
		files[i] = models.File{Filename: attachment.Filename, Content: body, ContentType: attachment.ContentType}
		if files[i].ContentType == "" {
			files[i].ContentType = cmp.Or(mime.TypeByExtension(path.Ext(attachment.Filename)), "application/octet-stream")
		}
	}

	return files, nil
}

func invalid(message string) error {
	return &actions.SendError{Status: http.StatusUnprocessableEntity, Code: "validation", Message: message}
}
