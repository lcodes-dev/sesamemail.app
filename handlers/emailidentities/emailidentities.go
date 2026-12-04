// Package emailidentities verifies single email addresses, for senders without a domain of their own.
package emailidentities

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/identities"
	"app/models"
)

type AddEmailIdentity struct {
	workspace *models.Workspace

	Email  string `json:"email" transform:"lowercase"`
	Region string `json:"region"`
}

func (f *AddEmailIdentity) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Region, rule.Required, models.ActiveRegion(f.workspace)),
	)
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	form := AddEmailIdentity{workspace: &workspace}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	identity, err := actions.AddIdentity(r, models.CurrentUser(r), &workspace, models.EmailIdentity, form.Email, form.Region)
	if err != nil {
		return web.Fail(err)
	}

	return identities.RedirectToShow(&workspace, &identity)
}
