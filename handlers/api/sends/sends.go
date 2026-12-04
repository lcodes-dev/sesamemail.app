package sends

import (
	"context"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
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
		return web.Fail(&actions.SendError{
			Status:  http.StatusUnprocessableEntity,
			Code:    "validation",
			Message: "The Idempotency-Key header can be at most 255 characters.",
		})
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
		rendered, err := render(r, &workspace, *form.Template, form.Data)
		if err != nil {
			return web.Fail(err)
		}
		subject, html, text = rendered.Subject, &rendered.HTML, rendered.Text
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

	return web.JSON(map[string]any{"id": message.ID, "state": message.State}).
		WithStatus(status).
		WithHeader("Location", "/v1/messages/"+message.ID.String())
}

func invalid(message string) error {
	return &actions.SendError{Status: http.StatusUnprocessableEntity, Code: "validation", Message: message}
}

// render always uses the approved version, so an unreviewed draft never reaches anyone.
func render(ctx context.Context, workspace *models.Workspace, slug string, data map[string]any) (actions.Rendered, error) {
	template, err := model.Related[models.Template](workspace, "templates").WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return actions.Rendered{}, invalid("There's no template called " + slug + ".")
	} else if err != nil {
		return actions.Rendered{}, err
	}
	if template.ApprovedVersionID == nil {
		return actions.Rendered{}, invalid("The template " + slug + " has no approved version.")
	}
	version, err := model.Find[models.TemplateVersion](ctx, *template.ApprovedVersionID)
	if err != nil {
		return actions.Rendered{}, err
	}
	if data == nil {
		data = map[string]any{}
	}

	rendered, err := actions.RenderVersion(&version, data)
	if err != nil {
		return rendered, invalid("The template " + slug + " didn't render. " + err.Error())
	}

	return rendered, nil
}
