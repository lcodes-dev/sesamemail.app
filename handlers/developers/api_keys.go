package developers

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/models"
)

type APIKeys struct{}

type CreateApiKey struct {
	Name string `json:"name"`
	// Scopes are what the key may do. Without any it may do everything.
	Scopes []models.Scope `json:"scopes"`
}

func (f *CreateApiKey) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Scopes, rule.Each(rule.In(append([]models.Scope{models.ScopeAll}, models.Scopes...)...))),
	)
}

func (APIKeys) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[CreateApiKey]()
	if err != nil {
		return web.Fail(err)
	}

	if len(form.Scopes) == 0 {
		form.Scopes = []models.Scope{models.ScopeAll}
	}
	user := models.CurrentUser(r)
	key, plaintext, err := models.IssueApiKey(r, &workspace, form.Name, form.Scopes, user)
	if err != nil {
		return web.Fail(err)
	}
	if err := auditKey(r, user, &key, "api_key.created"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "api_key", plaintext)

	return web.RedirectRoute("developers.show", "workspace", &workspace)
}

func (APIKeys) Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	key, err := model.Related[models.ApiKey](&workspace, "api_keys").FromRoute(r, "api_key")
	if err != nil {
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

	return web.RedirectRoute("developers.show", "workspace", &workspace)
}

func auditKey(ctx context.Context, user *models.User, key *models.ApiKey, action string) error {
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      action,
		WorkspaceID: &key.WorkspaceID,
		TargetType:  "api_key",
		TargetID:    key.ID.String(),
		Summary:     map[string]any{"name": key.Name, "scopes": key.Scopes.V},
	}.Record(ctx)

	return err
}
