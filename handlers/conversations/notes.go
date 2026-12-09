package conversations

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Notes leaves notes only the team sees.
type Notes struct{}

type Note struct {
	Body string `json:"body"`
}

func (f *Note) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(20_000)))
}

func (Notes) Store(r *web.Request) *web.Response {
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
	var form Note
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	if _, err := actions.Note(r, &conversation, models.CurrentUser(r), form.Body); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
