// Package tokens is the OAuth token endpoint: codes and refresh tokens in, access tokens out.
package tokens

import (
	"context"

	"go.laravel.com/web"

	"app/mcp/oauth"
	"app/models"
)

type TokenRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
}

func Store(r *web.Request) *web.Response {
	input, err := r.Bind[TokenRequest]()
	if err != nil {
		return web.Fail(err)
	}
	client, ok, err := oauth.Client(r, input.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return oauth.Refuse("invalid_client", "Unknown client_id.")
	}

	var access, refresh string
	switch input.GrantType {
	case "authorization_code":
		access, refresh, ok, err = exchange(r, &client, input)
	case "refresh_token":
		access, refresh, ok, err = models.RotateRefreshToken(r, &client, input.RefreshToken)
	default:
		return oauth.Refuse("unsupported_grant_type", "Use authorization_code or refresh_token.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return oauth.Refuse("invalid_grant", "The code or refresh token is invalid, expired or already used.")
	}

	return web.JSON(map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(models.AccessLifetime.Seconds()),
		"refresh_token": refresh,
		"scope":         oauth.Scope,
	}).WithHeader("Cache-Control", "no-store")
}

func exchange(ctx context.Context, client *models.OauthClient, input TokenRequest) (access, refresh string, ok bool, err error) {
	grant, ok, err := oauth.Redeem(ctx, input.Code)
	if err != nil || !ok {
		return "", "", false, err
	}
	if grant.ClientID != client.ClientID || grant.RedirectURI != input.RedirectURI || !grant.Verifies(input.CodeVerifier) {
		return "", "", false, nil
	}
	access, refresh, err = models.ConnectApp(ctx, grant.UserID, client, grant.WorkspaceID)

	return access, refresh, err == nil, err
}
