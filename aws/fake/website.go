package fake

import (
	"context"
	"errors"
	"strings"

	"app/website"
)

// Fetch stands in for the customer's website: a URL with "down" doesn't load, one with "soon" is a placeholder, and
// the rest are real sites with a privacy policy.
func (f *AWS) Fetch(ctx context.Context, rawURL string) (website.Page, error) {
	switch {
	case strings.Contains(rawURL, "down"):
		return website.Page{}, errors.New("connection refused")
	case strings.Contains(rawURL, "soon"):
		return website.Page{URL: rawURL, Status: 200, Body: "<h1>Coming soon</h1>"}, nil
	}

	return website.Page{URL: rawURL, Status: 200, Body: `<a href="/privacy">Privacy policy</a>`}, nil
}
