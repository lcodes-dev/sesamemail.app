package sends

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type SendEmail struct {
	From      string   `json:"from"`
	To        []string `json:"to" transform:"lowercase"`
	Cc        []string `json:"cc" transform:"lowercase"`
	Bcc       []string `json:"bcc" transform:"lowercase"`
	ReplyTo   []string `json:"reply_to"`
	Subject   string   `json:"subject"`
	HTML      *string  `json:"html"`
	Text      *string  `json:"text"`
	ClientRef *string  `json:"client_ref"`
	Region    string   `json:"region"`
}

func (f *SendEmail) Rules() validation.Rules {
	address := rule.Each(rule.Email, rule.Max(254))

	return validation.For(f,
		rule.Field(&f.From, rule.Required, rule.Max(320)),
		rule.Field(&f.To, rule.Required, address),
		rule.Field(&f.Cc, address),
		rule.Field(&f.Bcc, address),
		rule.Field(&f.ReplyTo, address),
		rule.Field(&f.Subject, rule.Required, rule.Max(998)),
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
	outgoing := actions.Outgoing{
		Payload: models.Payload{
			From:    form.From,
			To:      form.To,
			Cc:      form.Cc,
			Bcc:     form.Bcc,
			ReplyTo: form.ReplyTo,
			Subject: form.Subject,
			HTML:    form.HTML,
			Text:    form.Text,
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
