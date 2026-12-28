// Package oauth makes Sesame the OAuth authorization server AI apps sign in with before they call /mcp.
package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"
	"uuid"

	"app/models"
	"app/outbound"
	"app/services"
)

// Scope is what every AI app gets: everything the template tools do, nothing more.
const Scope = "templates:read templates:write"

// metadataFreshFor is how long a fetched metadata document is trusted: apps change them rarely.
const metadataFreshFor = 24 * time.Hour

func Issuer(ctx context.Context) string {
	return strings.TrimRight(config.From(ctx).App.URL, "/")
}

func Resource(ctx context.Context) string {
	return Issuer(ctx) + "/mcp"
}

// Client is the app a sign-in is for. An https client id is the address of a metadata document the app hosts; any
// other was registered here. A missing client is not an error: it comes back with ok false.
func Client(ctx context.Context, clientID string) (client models.OauthClient, ok bool, err error) {
	client, err = model.Query[models.OauthClient]().WhereEq("client_id", clientID).First(ctx)
	known := err == nil
	if err != nil && !db.IsNotFound(err) {
		return client, false, err
	}
	if !strings.HasPrefix(clientID, "https://") || known && client.UpdatedAt.Add(metadataFreshFor).After(date.Now(ctx)) {
		return client, known, nil
	}
	document, ok := metadata(ctx, clientID)
	if !ok {
		return client, known, nil
	}
	name := document.ClientName
	if name == "" {
		name = Host(clientID)
	}

	if known {
		return client, true, model.Update(ctx, &client, db.Values{"name": name, "redirect_uris": db.JSON[[]string]{V: document.RedirectURIs}})
	}
	client = models.OauthClient{ClientID: clientID, Name: name, RedirectURIs: db.JSON[[]string]{V: document.RedirectURIs}}

	return client, true, model.Create(ctx, &client)
}

type metadataDocument struct {
	ClientID     string   `json:"client_id"`
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

const maxMetadataBytes = 64 << 10

func metadata(ctx context.Context, address string) (metadataDocument, bool) {
	page, err := outbound.Get(ctx, services.From(ctx).Outbound.Timeout(5*time.Second), address, maxMetadataBytes)
	if err != nil || page.Status < 200 || page.Status >= 300 {
		slog.WarnContext(ctx, "couldn't fetch an OAuth client's metadata document", "status", page.Status, "error", err)
		return metadataDocument{}, false
	}
	var document metadataDocument
	err = json.Unmarshal(page.Body, &document)

	return document, err == nil && document.ClientID == address && len(document.RedirectURIs) > 0 &&
		!slices.ContainsFunc(document.RedirectURIs, func(uri string) bool { return !models.AcceptableRedirect(uri) })
}

func Host(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}

	return parsed.Hostname()
}

// Grant is what a person allowed, waiting for the app to trade its one-time code for tokens.
type Grant struct {
	UserID        uuid.UUID `json:"user_id"`
	ClientID      string    `json:"client_id"`
	WorkspaceID   uuid.UUID `json:"workspace_id"`
	RedirectURI   string    `json:"redirect_uri"`
	CodeChallenge string    `json:"code_challenge"`
}

func (g Grant) Code(ctx context.Context) (string, error) {
	code := str.Random(40)

	return code, cache.Put(ctx, key(code), g, time.Minute)
}

// Redeem finds the grant a code stands for. A code works once.
func Redeem(ctx context.Context, code string) (Grant, bool, error) {
	return cache.Pull[Grant](ctx, key(code))
}

// Verifies checks PKCE with S256: only the app that started the sign-in knows the verifier behind the challenge.
func (g Grant) Verifies(verifier string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))

	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(g.CodeChallenge)) == 1
}

func key(code string) string {
	return "oauth-code:" + models.HashToken(code)
}

// Refuse is an OAuth error response, in the shape apps expect from the token and registration endpoints.
func Refuse(code, description string) *web.Response {
	return web.JSON(map[string]string{"error": code, "error_description": description}).WithStatus(http.StatusBadRequest)
}
