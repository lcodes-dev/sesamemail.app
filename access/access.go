// Package access holds the middleware that decides who reaches which part of the app.
package access

import (
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/mcp/oauth"
	"app/models"
	"app/services"
)

// SetupPending hides the setup page once anybody has an account.
type SetupPending struct{}

func (SetupPending) Handle(r *web.Request, next web.Next) *web.Response {
	pending, err := actions.SetupPending(r)
	if err != nil {
		return web.Fail(err)
	}
	if !pending {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

// Saas hides sign-up from self-hosted Sesame, which keeps first-run setup and invitations.
type Saas struct{}

func (Saas) Handle(r *web.Request, next web.Next) *web.Response {
	if !services.From(r).Sesame.SaasEnabled {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

// PlatformStaff hides the admin area from everybody but platform staff.
type PlatformStaff struct{}

func (PlatformStaff) Handle(r *web.Request, next web.Next) *web.Response {
	if models.CurrentUser(r).PlatformRole == nil {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

// Member lets only the workspace's members in.
type Member struct{}

func (Member) Handle(r *web.Request, next web.Next) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ViewWorkspace(&workspace)); err != nil {
		return web.Fail(err)
	}

	return next(r)
}

func safe(r *web.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
}

// Recording every request would add a write to each send; a minute is close enough for "last used".
const recordUseEvery = time.Minute

// APIKey finds the unrevoked key in the request's bearer token.
func APIKey(r *web.Request) (*models.ApiKey, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}
	key, err := models.ActiveApiKey(r, token)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &key, touch(r, &key, key.LastUsedAt)
}

// MCPToken finds the unrevoked, unexpired personal access token in the request's bearer token.
func MCPToken(r *web.Request) (*models.PersonalAccessToken, error) {
	plaintext := r.BearerToken()
	if plaintext == "" {
		return nil, nil
	}
	token, err := models.ActiveAccessToken(r, plaintext)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &token, touch(r, &token, token.LastUsedAt)
}

func touch[T any](r *web.Request, credential *T, lastUsed *time.Time) error {
	now := date.Now(r)
	if lastUsed != nil && now.Sub(*lastUsed) < recordUseEvery {
		return nil
	}

	return model.Update(r, credential, db.Values{"last_used_at": now})
}

// OAuthChallenge tells an AI app that calls /mcp without a valid token where to find out how to sign in.
type OAuthChallenge struct{}

func (OAuthChallenge) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Status != http.StatusUnauthorized {
		return res
	}
	if res.Header == nil {
		res.Header = http.Header{}
	}

	return res.WithHeader("WWW-Authenticate", `Bearer resource_metadata="`+oauth.Issuer(r)+`/.well-known/oauth-protected-resource/mcp"`)
}
