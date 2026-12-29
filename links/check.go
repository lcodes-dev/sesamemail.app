package links

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/httpclient"
	"golang.org/x/net/publicsuffix"

	"app/dns"
	"app/outbound"
)

const (
	atOnce       = 8
	perHost      = 2
	perCheck     = 8 * time.Second
	maxRedirects = 5
	heavyImage   = 1 << 20
	userAgent    = "SesameMail-LinkCheck/1.0"
)

type Verdict string

const (
	Fine    Verdict = "ok"
	Warning Verdict = "warning"
	Broken  Verdict = "broken"
	// Unsure is a site that refuses automated checks or is slow; a person has to look.
	Unsure Verdict = "unsure"
)

// Result is what came of checking one link.
type Result struct {
	URL     string  `json:"url"`
	Text    string  `json:"text"`
	Image   bool    `json:"image"`
	Verdict Verdict `json:"verdict"`
	Reason  string  `json:"reason"`
	// Chain is every address a redirect led through, the last one being where people end up.
	Chain []string `json:"chain"`
}

var shorteners = []string{"bit.ly", "tinyurl.com", "t.co", "goo.gl", "ow.ly", "is.gd", "buff.ly", "rebrand.ly", "cutt.ly", "lnkd.in"}

// refusals are how sites answer automated checks: they say nothing about the link.
var refusals = []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusTooManyRequests, 999}

// Check tries every link, a few at once and gently on each site. Links it can't get to before ctx ends are unsure.
func Check(ctx context.Context, client *httpclient.Client, found []Link) []Result {
	results := make([]Result, len(found))
	turns := make(chan struct{}, atOnce)
	hosts := map[string]chan struct{}{}
	for _, link := range found {
		if host := hostOf(link.URL); hosts[host] == nil {
			hosts[host] = make(chan struct{}, perHost)
		}
	}
	var checks sync.WaitGroup
	for i, link := range found {
		checks.Go(func() {
			host := hosts[hostOf(link.URL)]
			host <- struct{}{}
			turns <- struct{}{}
			defer func() { <-turns; <-host }()
			results[i] = checkOne(ctx, client, link)
		})
	}
	checks.Wait()

	return results
}

type answer struct {
	status int
	size   int64
	chain  []string
	err    error
}

func checkOne(ctx context.Context, client *httpclient.Client, link Link) Result {
	result := Result{URL: link.URL, Text: link.Text, Image: link.Image, Chain: []string{}}
	ctx, cancel := context.WithTimeout(ctx, perCheck)
	defer cancel()

	got := ask(ctx, client, http.MethodHead, link.URL)
	if got.err != nil || got.status >= 400 {
		// Plenty of servers answer HEAD wrongly, so only a GET decides.
		got = ask(ctx, client, http.MethodGet, link.URL)
	}
	result.Chain = append(result.Chain, got.chain...)
	result.Verdict, result.Reason = judge(link, got)

	return result
}

func ask(ctx context.Context, client *httpclient.Client, method, address string) answer {
	var got answer
	client = client.UserAgent(userAgent).CheckRedirect(func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return errTooManyRedirects
		}
		got.chain = append(got.chain, req.URL.String())

		return nil
	})
	if method == http.MethodGet {
		client = client.Header("Range", "bytes=0-0")
	}
	res, err := client.Stream(ctx, method, address)
	if err != nil {
		got.err = err
		return got
	}
	defer res.Body.Close()
	got.status, got.size = res.StatusCode, contentSize(res)

	return got
}

func contentSize(res *http.Response) int64 {
	if res.StatusCode == http.StatusPartialContent {
		if _, total, ok := strings.Cut(res.Header.Get("Content-Range"), "/"); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(total), 10, 64); err == nil {
				return n
			}
		}
	}

	return res.ContentLength
}

var errTooManyRedirects = errors.New("too many redirects")

func judge(link Link, got answer) (Verdict, string) {
	if got.err != nil {
		return judgeFailure(got.err)
	}
	switch {
	case slices.Contains(refusals, got.status):
		return Unsure, "The site doesn’t let Sesame check it. Open it yourself."
	case got.status == http.StatusRequestedRangeNotSatisfiable:
		return Fine, ""
	case got.status >= 400:
		return Broken, "Answers " + strconv.Itoa(got.status) + strings.TrimRight(" "+http.StatusText(got.status), " ") + "."
	}

	return judgeWorking(link, got)
}

func judgeFailure(err error) (Verdict, string) {
	switch {
	case errors.Is(err, errTooManyRedirects):
		return Broken, "Redirects in a circle."
	case errors.Is(err, outbound.ErrPrivateAddress):
		return Broken, "Isn’t on the public internet."
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return Unsure, "Took too long to answer. Open it yourself."
	}
	if timeout, ok := errors.AsType[net.Error](err); ok && timeout.Timeout() {
		return Unsure, "Took too long to answer. Open it yourself."
	}
	if lookup, ok := errors.AsType[*net.DNSError](err); ok {
		if lookup.IsNotFound {
			return Broken, "The domain doesn’t exist."
		}
		return Unsure, "The domain couldn’t be looked up just now."
	}

	return Broken, "Can’t connect to the site, or its certificate isn’t valid."
}

func judgeWorking(link Link, got answer) (Verdict, string) {
	host := hostOf(link.URL)
	end := host
	if len(got.chain) > 0 {
		end = hostOf(got.chain[len(got.chain)-1])
	}
	shown := shownDomain(link.Text)
	switch {
	case link.Image && got.size > heavyImage:
		return Warning, "Is over 1 MB, so it loads slowly."
	case slices.Contains(shorteners, host):
		return Warning, "Spam filters distrust link shorteners. Use the full address."
	case strings.HasPrefix(strings.ToLower(link.URL), "http://"):
		return Warning, "Starts with http://, not https://."
	case link.Image:
		return Fine, ""
	case dns.OrganizationalDomain(end) != dns.OrganizationalDomain(host):
		return Warning, "Leads to " + end + "."
	case shown != "" && dns.OrganizationalDomain(shown) != dns.OrganizationalDomain(host):
		return Warning, "The text says " + shown + ", but it goes to " + host + "."
	}

	return Fine, ""
}

// shownDomain is the domain a link's text claims to go to, if the text is an address.
func shownDomain(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, " @") || !strings.Contains(text, ".") {
		return ""
	}
	if !isWeb(text) {
		text = "https://" + text
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return ""
	}
	if _, known := publicsuffix.PublicSuffix(parsed.Hostname()); !known {
		return ""
	}

	return strings.ToLower(parsed.Hostname())
}
