// Package website reads a sender's public website the way an AWS reviewer would glance at it before granting
// production access: does it load, is it the sender's own, and does it say how it treats personal data.
package website

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"

	"app/dns"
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

// System fetches pages over the internet. It only connects to public addresses, so a URL someone types can't make
// Sesame reach its own network.
type System struct{}

const maxBody = 512 << 10

var errPrivateAddress = errors.New("the address isn't public")

func (System) Fetch(ctx context.Context, rawURL string) (Page, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: publicOnly}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}

			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Sesame website check)")
	resp, err := client.Do(req)
	if err != nil {
		return Page{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return Page{}, err
	}

	return Page{URL: resp.Request.URL.String(), Status: resp.StatusCode, Body: string(body)}, nil
}

func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return fmt.Errorf("%s: %w", host, errPrivateAddress)
	}

	return nil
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
