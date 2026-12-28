package templates

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
)

// Variables are what an email can say about each person.
type Variables struct{}

type VariableOptions struct {
	// List narrows them to what its people have.
	List *uuid.UUID `json:"list"`
}

func (f *VariableOptions) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.List))
}

func (Variables) Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	options, err := r.Query[VariableOptions]()
	if err != nil {
		return web.Fail(err)
	}
	variables, err := actions.VariablesOf(r, workspace.ID, options.List)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(variables)
}
