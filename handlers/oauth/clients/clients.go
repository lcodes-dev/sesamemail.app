// Package clients is dynamic client registration, for AI apps that don't host a client metadata document.
package clients

import (
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/internal/mcp/oauth"
	"app/models"
)

type Registration struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

func Store(r *web.Request) *web.Response {
	registration, err := r.JSON[Registration]()
	if err != nil {
		return web.Fail(err)
	}
	if len(registration.RedirectURIs) == 0 || slices.ContainsFunc(registration.RedirectURIs, func(uri string) bool { return !models.AcceptableRedirect(uri) }) {
		return oauth.Refuse("invalid_redirect_uri", "Redirect URIs must be https, http to localhost, or an app's own scheme.")
	}
	name := []rune(strings.TrimSpace(registration.ClientName))
	if len(name) == 0 {
		name = []rune("AI app")
	}

	client := models.OauthClient{
		ClientID:     "ssm_client_" + str.Random(24),
		Name:         string(name[:min(len(name), 80)]),
		RedirectURIs: db.JSON[[]string]{V: registration.RedirectURIs},
	}
	if err := model.Create(r, &client); err != nil {
		return web.Fail(err)
	}

	return web.Created(map[string]any{
		"client_id":                  client.ClientID,
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs.V,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}
