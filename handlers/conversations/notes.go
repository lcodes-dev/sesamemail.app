package conversations

import (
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
	_, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Note]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.Note(r, &conversation, models.CurrentUser(r), form.Body); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
