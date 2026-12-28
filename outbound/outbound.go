// Package outbound makes requests to addresses people type, such as a webhook endpoint or a link in an email. It only
// connects to public addresses, so none of them can make Sesame reach its own network.
package outbound

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"go.laravel.com/httpclient"
)

const maxRedirects = 5

var ErrPrivateAddress = errors.New("the address isn't public")

// Client is what every request to an address someone typed goes through. allowPrivate lifts the public-only rule for
// a self-hosted install whose own systems are the ones to reach.
func Client(allowPrivate bool) *httpclient.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !allowPrivate {
		dialer.Control = publicOnly
	}

	return httpclient.Timeout(10 * time.Second).
		UserAgent("SesameMail/1.0").
		Transport(&http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     30 * time.Second,
		}).
		CheckRedirect(func(_ *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}

			return nil
		})
}

// Page is what an address answered, with at most as much of its body as was asked for.
type Page struct {
	// URL is where the request ended up, after redirects.
	URL    string
	Status int
	Header http.Header
	Body   []byte
}

// Get reads up to limit bytes of a page, so a huge or endless one can't fill the memory.
func Get(ctx context.Context, client *httpclient.Client, url string, limit int64) (Page, error) {
	res, err := client.Stream(ctx, http.MethodGet, url)
	if err != nil {
		return Page{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return Page{}, err
	}
	page := Page{URL: url, Status: res.StatusCode, Header: res.Header, Body: body}
	if res.Request != nil {
		page.URL = res.Request.URL.String()
	}

	return page, nil
}

// carrierNAT is the shared address space of RFC 6598, which hosting providers use for their internal network.
var carrierNAT = netip.MustParsePrefix("100.64.0.0/10")

// publicOnly runs on the address the name resolved to, right before connecting, so a name that changes its answer
// between a check and the request gets nowhere.
func publicOnly(_, address string, _ syscall.RawConn) error {
	addressPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := addressPort.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || carrierNAT.Contains(ip) {
		return fmt.Errorf("%s: %w", ip, ErrPrivateAddress)
	}

	return nil
}
