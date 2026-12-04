package models

import (
	"net"
	"net/url"
	"time"

	"go.laravel.com/db"
	"uuid"
)

// OauthClient is an AI app that signs people in to Sesame: registered by itself, or known by its client metadata
// document's URL.
type OauthClient struct {
	ID           uuid.UUID         `json:"id"`
	ClientID     string            `json:"client_id"`
	Name         string            `json:"name"`
	RedirectURIs db.JSON[[]string] `json:"redirect_uris" db:"redirect_uris"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// AllowsRedirect matches loopback addresses on any port: desktop apps listen on a port they pick per sign-in.
func (c *OauthClient) AllowsRedirect(uri string) bool {
	wanted, err := url.Parse(uri)
	if err != nil {
		return false
	}
	for _, registered := range c.RedirectURIs.V {
		known, err := url.Parse(registered)
		if err != nil {
			continue
		}
		if isLoopback(known) && isLoopback(wanted) {
			known.Host = known.Hostname()
			if port := wanted.Port(); port != "" {
				known.Host = net.JoinHostPort(known.Hostname(), port)
			}
		}
		if known.String() == wanted.String() {
			return true
		}
	}

	return false
}

// Host is where the app lives: its metadata document's host, or else where it sends people back to.
func (c *OauthClient) Host() string {
	for _, address := range append([]string{c.ClientID}, c.RedirectURIs.V...) {
		if parsed, err := url.Parse(address); err == nil && parsed.Hostname() != "" {
			return parsed.Hostname()
		}
	}

	return ""
}

// AcceptableRedirect allows https anywhere, plain http only back to the user's own machine, or an app's own scheme.
func AcceptableRedirect(uri string) bool {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme == "" {
		return false
	}
	switch parsed.Scheme {
	case "https":
		return parsed.Host != ""
	case "http":
		return isLoopback(parsed)
	case "javascript", "data", "file", "vbscript", "about", "blob":
		return false
	}

	return true
}

func isLoopback(u *url.URL) bool {
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return u.Scheme == "http"
	}

	return false
}
