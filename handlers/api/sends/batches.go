package sends

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
)

// Batches sends up to 100 emails in one request. Each is accepted or refused on its own.
type Batches struct{}

type SendBatch struct {
	// Messages are checked one by one, so a mistake in one doesn't refuse the others.
	Messages []map[string]any `json:"messages"`
}

func (f *SendBatch) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Messages, rule.Required, rule.Max(100)))
}

type refusal struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details"`
}

func (Batches) Store(r *web.Request) *web.Response {
	form, err := r.Validate[SendBatch]()
	if err != nil {
		return web.Fail(err)
	}
	idempotencyKey, err := idempotencyKeyOf(r)
	if err != nil {
		return web.Fail(err)
	}

	results := make([]any, len(form.Messages))
	for i, fields := range form.Messages {
		itemKey := ""
		if idempotencyKey != "" {
			itemKey = "batch:" + strconv.Itoa(i) + ":" + idempotencyKey
		}
		message, err := sendItem(r, fields, itemKey)
		if refused, ok := errors.AsType[*actions.SendError](err); ok {
			results[i] = map[string]any{"error": refusal{Code: refused.Code, Message: refused.Message, Details: refused.Details}}
			continue
		} else if err != nil {
			return web.Fail(err)
		}
		results[i] = queued{ID: message.ID, State: message.State}
	}

	return web.JSON(map[string]any{"data": results}).WithStatus(http.StatusAccepted)
}

func sendItem(r *web.Request, fields map[string]any, idempotencyKey string) (models.Message, error) {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return models.Message{}, err
	}
	var form SendEmail
	if err := json.Unmarshal(encoded, &form); err != nil {
		return models.Message{}, invalid("One of the fields has the wrong type: " + err.Error())
	}
	for _, addresses := range [][]string{form.To, form.Cc, form.Bcc} {
		for i := range addresses {
			addresses[i] = strings.ToLower(strings.TrimSpace(addresses[i]))
		}
	}
	problems, err := validation.Validate(r, &form)
	if err != nil {
		return models.Message{}, err
	}
	if len(problems) > 0 {
		refused := &actions.SendError{Status: http.StatusUnprocessableEntity, Code: "validation", Details: map[string]any{}}
		for field, messages := range problems.All() {
			refused.Details[field] = messages
			if refused.Message == "" {
				refused.Message = slices.Concat(messages, []string{""})[0]
			}
		}
		return models.Message{}, refused
	}
	workspace := access.Workspace(r)
	message, _, err := send(r, &workspace, r.User[models.ApiKey](), &form, idempotencyKey)

	return message, err
}
