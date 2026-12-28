// Package website reads a sender's public website the way an AWS reviewer would glance at it before granting
// production access: does it load, is it the sender's own, and does it say how it treats personal data.
package website

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"go.laravel.com/httpclient"

	"app/dns"
	"app/outbound"
)

// Page is what a website answered.
type Page struct {
	// URL is where the request ended up, after redirects.
	URL    string
	Status int
	Body   string
}

// Fetcher loads a page.
type Fetcher interface {
	Fetch(ctx context.Context, rawURL string) (Page, error)
}

// System fetches pages over the internet.
type System struct{ Client *httpclient.Client }

const maxBody = 512 << 10

func (s System) Fetch(ctx context.Context, rawURL string) (Page, error) {
	page, err := outbound.Get(ctx, s.Client.UserAgent("Mozilla/5.0 (compatible; Sesame website check)"), rawURL, maxBody)

	return Page{URL: page.URL, Status: page.Status, Body: string(page.Body)}, err
}

// Problem is the first thing a reviewer would object to, or empty when the page passes.
type Problem string

const (
	Unreachable Problem = "unreachable"
	Placeholder Problem = "placeholder"
	OtherDomain Problem = "other_domain"
	NoPrivacy   Problem = "no_privacy_policy"
)

var (
	placeholders = regexp.MustCompile(`(?i)coming soon|under construction|domain (is )?for sale|buy this domain|parked free|this domain may be for sale|default web page|welcome to nginx|it works!`)
	privacy      = regexp.MustCompile(`(?i)privacy|datenschutz|confidentialit|privacidad`)
)

// Check says what's wrong with the page for a sender on domain, judged by organizational domain: www.acme.io and
// mail.acme.io both belong to acme.io.
func Check(page Page, err error, domain string) Problem {
	if err != nil || page.Status < 200 || page.Status > 299 {
		return Unreachable
	}
	if placeholders.MatchString(page.Body) {
		return Placeholder
	}
	parsed, parseErr := url.Parse(page.URL)
	if parseErr != nil || dns.OrganizationalDomain(strings.ToLower(parsed.Hostname())) != dns.OrganizationalDomain(strings.ToLower(domain)) {
		return OtherDomain
	}
	if !privacy.MatchString(page.Body) {
		return NoPrivacy
	}

	return ""
}
