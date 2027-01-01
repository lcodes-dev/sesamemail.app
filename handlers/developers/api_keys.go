package developers

import (
	"context"
	"time"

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
	Scopes    []models.Scope `json:"scopes"`
	ExpiresAt *time.Time     `json:"expires_at"`
}

func (f *CreateApiKey) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Scopes, rule.Each(rule.In(append([]models.Scope{models.ScopeAll}, models.Scopes...)...))),
		rule.Field(&f.ExpiresAt, rule.Message(rule.After(date.Now(r)), "Pick a time in the future.")),
	), nil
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
	key, plaintext, err := models.IssueApiKey(r, &workspace, form.Name, form.Scopes, form.ExpiresAt, user)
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
	summary := map[string]any{"name": key.Name, "scopes": key.Scopes.V}
	if key.ExpiresAt != nil {
		summary["expires_at"] = key.ExpiresAt
	}
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      action,
		WorkspaceID: &key.WorkspaceID,
		TargetType:  "api_key",
		TargetID:    key.ID.String(),
		Summary:     summary,
	}.Record(ctx)

	return err
}
