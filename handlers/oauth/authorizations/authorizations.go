// Package authorizations is the consent page an AI app sends a person to when it signs in.
package authorizations

import (
	"context"
	"net/http"
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mcp/oauth"
	"app/models"
)

type AuthorizationRequest struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	State               string `json:"state"`
}

type Decision struct {
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	CodeChallenge string `json:"code_challenge"`
	State         string `json:"state"`
	Workspace     string `json:"workspace"`
	Allow         bool   `json:"allow"`
}

func (f *Decision) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required),
		rule.Field(&f.RedirectURI, rule.Required),
		rule.Field(&f.CodeChallenge, rule.Required),
	)
}

type workspaceOption struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type consentRequest struct {
	ClientID      string  `json:"client_id"`
	RedirectURI   string  `json:"redirect_uri"`
	CodeChallenge string  `json:"code_challenge"`
	State         *string `json:"state"`
}

func Create(r *web.Request) *web.Response {
	request, err := r.Query[AuthorizationRequest]()
	if err != nil {
		return web.Fail(err)
	}
	client, ok, err := trusted(r, request.ClientID, request.RedirectURI)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return inertia.Render("oauth/Authorize", inertia.Props{
			"error": "This app's sign-in link is broken: Sesame doesn't know it or where it wants to go back to.",
		})
	}
	if request.ResponseType != "code" || request.CodeChallenge == "" || request.CodeChallengeMethod != "S256" {
		return backToApp(request.RedirectURI, url.Values{"error": {"invalid_request"}}, request.State, oauth.Issuer(r))
	}

	user := models.CurrentUser(r)
	member, err := models.WorkspacesOf(user).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	workspaces := []workspaceOption{}
	for i := range member {
		if models.EditTemplates(&member[i])(r, user) == nil {
			workspaces = append(workspaces, workspaceOption{Slug: member[i].Slug, Name: member[i].Name})
		}
	}

	return inertia.Render("oauth/Authorize", inertia.Props{
		"app":        client.Name,
		"app_host":   oauth.Host(request.RedirectURI),
		"workspaces": workspaces,
		"request": consentRequest{
			ClientID:      client.ClientID,
			RedirectURI:   request.RedirectURI,
			CodeChallenge: request.CodeChallenge,
			State:         models.OptionalString(request.State),
		},
	})
}

func Store(r *web.Request) *web.Response {
	decision, err := r.Validate[Decision]()
	if err != nil {
		return web.Fail(err)
	}
	if _, ok, err := trusted(r, decision.ClientID, decision.RedirectURI); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusBadRequest)
	}
	if !decision.Allow {
		return backToApp(decision.RedirectURI, url.Values{"error": {"access_denied"}}, decision.State, oauth.Issuer(r))
	}
	user := models.CurrentUser(r)
	workspace, err := models.WorkspacesOf(user).WhereEq("slug", decision.Workspace).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}

	code, err := oauth.Grant{
		UserID:        user.ID,
		ClientID:      decision.ClientID,
		WorkspaceID:   workspace.ID,
		RedirectURI:   decision.RedirectURI,
		CodeChallenge: decision.CodeChallenge,
	}.Code(r)
	if err != nil {
		return web.Fail(err)
	}

	return backToApp(decision.RedirectURI, url.Values{"code": {code}}, decision.State, oauth.Issuer(r))
}

// trusted is the app, when the redirect address is one it registered: only then can the code safely go there.
func trusted(ctx context.Context, clientID, redirectURI string) (models.OauthClient, bool, error) {
	client, ok, err := oauth.Client(ctx, clientID)

	return client, ok && client.AllowsRedirect(redirectURI), err
}

func backToApp(redirectURI string, params url.Values, state, issuer string) *web.Response {
	target, err := url.Parse(redirectURI)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	query := target.Query()
	for key, values := range params {
		query[key] = values
	}
	if state != "" {
		query.Set("state", state)
	}
	query.Set("iss", issuer)
	target.RawQuery = query.Encode()

	return inertia.Location(target.String())
}
