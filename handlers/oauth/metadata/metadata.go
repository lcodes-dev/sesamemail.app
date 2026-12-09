// Package metadata serves the documents AI apps read to find out how to sign in to /mcp.
package metadata

import (
	"strings"

	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/internal/mcp/oauth"
)

func ProtectedResource(r *web.Request) *web.Response {
	return web.JSON(map[string]any{
		"resource":                 oauth.Resource(r),
		"resource_name":            "Sesame",
		"authorization_servers":    []string{oauth.Issuer(r)},
		"scopes_supported":         strings.Fields(oauth.Scope),
		"bearer_methods_supported": []string{"header"},
	})
}

func AuthorizationServer(r *web.Request) *web.Response {
	endpoints := map[string]string{}
	for field, name := range map[string]string{
		"authorization_endpoint": "oauth.authorize",
		"token_endpoint":         "oauth.token",
		"registration_endpoint":  "oauth.register",
	} {
		url, err := urls.Route(r, name)
		if err != nil {
			return web.Fail(err)
		}
		endpoints[field] = url
	}

	return web.JSON(map[string]any{
		"issuer":                                         oauth.Issuer(r),
		"authorization_endpoint":                         endpoints["authorization_endpoint"],
		"token_endpoint":                                 endpoints["token_endpoint"],
		"registration_endpoint":                          endpoints["registration_endpoint"],
		"client_id_metadata_document_supported":          true,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"authorization_response_iss_parameter_supported": true,
		"scopes_supported":                               strings.Fields(oauth.Scope),
	})
}
