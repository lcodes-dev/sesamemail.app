package apikeys

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type CreateApiKey struct {
	Name  string       `json:"name"`
	Scope models.Scope `json:"scope"`
}

func (f *CreateApiKey) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Scope, rule.In(models.FullScope, models.SendScope, models.ReadScope)),
	)
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	keys, err := model.Related[models.ApiKey](&workspace, "api_keys").WhereNull("revoked_at").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("api_keys/Index", inertia.Props{
		"keys":       keys,
		"send_url":   config.From(r).App.URL + "/v1/send",
		"can_manage": canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CreateApiKey]()
	if err != nil {
		return web.Fail(err)
	}

	scope := form.Scope
	if scope == "" {
		scope = models.SendScope
	}
	user := models.CurrentUser(r)
	key, plaintext, err := models.IssueApiKey(r, &workspace, form.Name, scope, user)
	if err != nil {
		return web.Fail(err)
	}
	if err := audit(r, user, &key, "api_key.created"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "api_key", plaintext)

	return web.RedirectRoute("api-keys.index", "workspace", workspace.Slug)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	key, err := model.Related[models.ApiKey](&workspace, "api_keys").FromRoute(r, "api_key")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if err := model.Update(r, &key, db.Values{"revoked_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	if err := audit(r, user, &key, "api_key.revoked"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", key.Name+" was revoked.")

	return web.RedirectRoute("api-keys.index", "workspace", workspace.Slug)
}

func audit(r *web.Request, user *models.User, key *models.ApiKey, action string) error {
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      action,
		WorkspaceID: &key.WorkspaceID,
		TargetType:  "api_key",
		TargetID:    key.ID.String(),
		Summary:     map[string]any{"name": key.Name, "scope": key.Scope},
	}.Record(r)

	return err
}
