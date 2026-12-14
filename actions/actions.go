// Package actions holds the steps that several handlers, jobs or commands share.
package actions

import (
	"net/url"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Invalid fails like a form would, with message on field.
func Invalid(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

// IsLocalHost reports whether host is a loopback or local development hostname.
func IsLocalHost(host string) bool {
	host = strings.ToLower(host)

	return host == "localhost" || strings.HasPrefix(host, "127.") || host == "::1" ||
		strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal")
}

// IsPublicHTTPS reports whether raw is an https URL pointing at a public host.
func IsPublicHTTPS(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" {
		return false
	}
	host := parsed.Hostname()

	return host != "" && !strings.Contains(host, ":") && !IsLocalHost(host)
}
