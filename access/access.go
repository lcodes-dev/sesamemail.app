// Package access holds the middleware that decides who reaches which part of the app.
package access

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/log"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/billing"
	"app/mcp/oauth"
	"app/models"
	"app/services"
)

type workspaceKey struct{}

// Workspace returns the workspace resolved by Member middleware. Panics outside a workspace route.
func Workspace(ctx context.Context) models.Workspace {
	workspace, ok := WorkspaceOf(ctx)
	if !ok {
		panic("access.Workspace: context has no workspace; use behind access.Member middleware")
	}

	return workspace
}

// WorkspaceOf returns the workspace resolved by Member middleware, if present on ctx.
func WorkspaceOf(ctx context.Context) (models.Workspace, bool) {
	workspace, ok := ctx.Value(workspaceKey{}).(models.Workspace)

	return workspace, ok
}

// Guest sends already signed-in visitors to the app instead of login or sign-up pages.
type Guest struct{}

func (Guest) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		return web.RedirectRoute("overview")
	}

	return next(r)
}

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

// BlogNewsletters hides making campaigns from a blog, unless it's switched on.
type BlogNewsletters struct{}

func (BlogNewsletters) Handle(r *web.Request, next web.Next) *web.Response {
	if !services.From(r).Sesame.BlogNewsletters {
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

	ctx := context.WithValue(r.Context(), workspaceKey{}, workspace)
	ctx = log.With(ctx, "workspace", workspace.Slug)

	return next(r.WithContext(ctx))
}

// Recording every request would add a write to each send; a minute is close enough for "last used".
const recordUseEvery = time.Minute

// APIKey finds the unrevoked key in the request's bearer token.
func APIKey(r *web.Request) (*models.ApiKey, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, auth.ErrUserNotFound
	}
	key, err := models.ActiveApiKey(r, token)
	if err != nil {
		return nil, err
	}

	return &key, touch(r, &key, key.LastUsedAt)
}

// MCPToken finds the unrevoked, unexpired token of an AI app in the request's bearer token.
func MCPToken(r *web.Request) (*models.PersonalAccessToken, error) {
	plaintext := r.BearerToken()
	if plaintext == "" {
		return nil, auth.ErrUserNotFound
	}
	token, err := models.ActiveAccessToken(r, plaintext)
	if err != nil {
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

// Marketing keeps lists, contacts and campaigns to plans with the Marketing add-on; the page offers to add it.
type Marketing struct{}

func (Marketing) Handle(r *web.Request, next web.Next) *web.Response {
	workspace := Workspace(r)
	gate, err := billing.GateOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if gate.Has(models.Marketing) {
		return next(r)
	}

	return renderPlanRequired(r, &workspace, models.Marketing)
}

// Mailboxes keeps inboxes to plans with the Inbox add-on. A workspace that had inboxes can still read them: they turn
// read-only until Inbox is added back.
type Mailboxes struct{}

func (Mailboxes) Handle(r *web.Request, next web.Next) *web.Response {
	workspace := Workspace(r)
	gate, err := billing.GateOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if gate.Has(models.Mailboxes) {
		return next(r)
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		kept, err := model.Query[models.Inbox]().WhereEq("workspace_id", workspace.ID).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if kept {
			return next(r)
		}
	}

	return renderPlanRequired(r, &workspace, models.Mailboxes)
}

func renderPlanRequired(r *web.Request, workspace *models.Workspace, feature models.Feature) *web.Response {
	summary, err := billing.SummaryOf(r, workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageBilling(workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("PlanRequired", inertia.Props{
		"feature":            feature,
		"billing":            summary,
		"can_manage_billing": canManage,
	})
}

// KeyWorkspace loads the workspace an API key belongs to, for Workspace to return.
type KeyWorkspace struct{}

func (KeyWorkspace) Handle(r *web.Request, next web.Next) *web.Response {
	key := auth.User[models.ApiKey](r)
	workspace, err := model.Find[models.Workspace](r, key.WorkspaceID)
	if err != nil {
		return web.Fail(err)
	}

	return next(r.WithContext(context.WithValue(r.Context(), workspaceKey{}, workspace)))
}

// MailgunKey signs in an app that speaks Mailgun's API: the user name "api", with a Sesame key as the password.
type MailgunKey struct{}

func (MailgunKey) Handle(r *web.Request, next web.Next) *web.Response {
	_, plaintext, _ := r.BasicAuth()
	if plaintext == "" {
		return web.Fail(&actions.SendError{Status: http.StatusUnauthorized, Message: "Sesame doesn't know this API key. Copy one from the Developers page in Sesame."})
	}
	key, err := models.ActiveApiKey(r, plaintext)
	if db.IsNotFound(err) {
		return web.Fail(&actions.SendError{Status: http.StatusUnauthorized, Message: "Sesame doesn't know this API key. Copy one from the Developers page in Sesame."})
	} else if err != nil {
		return web.Fail(err)
	}
	if !key.Allows(models.ScopeSend) {
		return web.Fail(&actions.SendError{Status: http.StatusForbidden, Message: "This API key can't send email. Create one that can on the Developers page in Sesame."})
	}
	if err := touch(r, &key, key.LastUsedAt); err != nil {
		return web.Fail(err)
	}
	workspace, err := model.Find[models.Workspace](r, key.WorkspaceID)
	if err != nil {
		return web.Fail(err)
	}
	ctx := context.WithValue(r.Context(), workspaceKey{}, workspace)

	return next(r.WithContext(context.WithValue(ctx, mailgunKey{}, key)))
}

type mailgunKey struct{}

// KeyOfMailgun is the key MailgunKey let in.
func KeyOfMailgun(ctx context.Context) *models.ApiKey {
	key := ctx.Value(mailgunKey{}).(models.ApiKey)

	return &key
}

// Scope answers a route with 403 when the API key wasn't given access to it.
type Scope models.Scope

func (s Scope) Handle(r *web.Request, next web.Next) *web.Response {
	if key := auth.User[models.ApiKey](r); key.Allows(models.Scope(s)) {
		return next(r)
	}

	return web.Fail(&actions.SendError{
		Status:  http.StatusForbidden,
		Code:    "scope",
		Message: "This API key doesn't have the " + string(s) + " access. Create one that does on the Developers page.",
		Details: map[string]any{"scope": string(s)},
	})
}

// MarketingAPI answers the lists and contacts API with 402 plan_required without the Marketing add-on.
type MarketingAPI struct{}

func (MarketingAPI) Handle(r *web.Request, next web.Next) *web.Response {
	workspace := Workspace(r)
	gate, err := billing.GateOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if gate.Has(models.Marketing) {
		return next(r)
	}

	return web.Fail(&actions.SendError{
		Status:  http.StatusPaymentRequired,
		Code:    "plan_required",
		Message: "This needs the Marketing add-on. The workspace owner can add it in Settings.",
		Details: map[string]any{"feature": models.Marketing},
	})
}
