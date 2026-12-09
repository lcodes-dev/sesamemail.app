package developers

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type APIKeys struct{}

type CreateApiKey struct {
	Name string `json:"name"`
}

func (f *CreateApiKey) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
	)
}

// Index sends the old API keys page to Developers.
func (APIKeys) Index(r *web.Request) *web.Response {
	return web.RedirectRoute("developers.show", "workspace", r.PathValue("workspace"))
}

func (APIKeys) Store(r *web.Request) *web.Response {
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

	user := models.CurrentUser(r)
	key, plaintext, err := models.IssueApiKey(r, &workspace, form.Name, user)
	if err != nil {
		return web.Fail(err)
	}
	if err := auditKey(r, user, &key, "api_key.created"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "api_key", plaintext)

	return web.RedirectRoute("developers.show", "workspace", workspace.Slug)
}

func (APIKeys) Destroy(r *web.Request) *web.Response {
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
	if err := auditKey(r, user, &key, "api_key.revoked"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", key.Name+" was revoked.")

	return web.RedirectRoute("developers.show", "workspace", workspace.Slug)
}

func auditKey(r *web.Request, user *models.User, key *models.ApiKey, action string) error {
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      action,
		WorkspaceID: &key.WorkspaceID,
		TargetType:  "api_key",
		TargetID:    key.ID.String(),
		Summary:     map[string]any{"name": key.Name},
	}.Record(r)

	return err
}
