// Package links checks that the links and images of an email work before it's sent, and adds UTM tags to them.
package links

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Link is one address an email points to, the first time it does.
type Link struct {
	URL   string
	Text  string
	Image bool
}

// Extract lists what a rendered email links to and shows, without the mail and phone links and anchors.
func Extract(source string) []Link {
	var found []Link
	seen := map[string]int{}
	open := -1
	tokens := html.NewTokenizer(strings.NewReader(source))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return found
		}
		token := tokens.Token()
		switch {
		case kind == html.TextToken && open >= 0:
			found[open].Text = strings.TrimSpace(strings.Join(strings.Fields(found[open].Text+" "+token.Data), " "))
		case kind == html.EndTagToken && token.DataAtom == atom.A:
			open = -1
		case kind == html.StartTagToken || kind == html.SelfClosingTagToken:
			attribute := map[atom.Atom]string{atom.A: "href", atom.Area: "href", atom.Img: "src"}[token.DataAtom]
			address := strings.TrimSpace(valueOf(token, attribute))
			if attribute == "" || !isWeb(address) {
				continue
			}
			_, known := seen[address]
			if !known {
				seen[address] = len(found)
				found = append(found, Link{URL: address, Text: valueOf(token, "alt"), Image: token.DataAtom == atom.Img})
			}
			if token.DataAtom == atom.A {
				open = -1
				if !known {
					open = len(found) - 1
				}
			}
		}
	}
}

func valueOf(token html.Token, name string) string {
	for _, attribute := range token.Attr {
		if attribute.Key == name {
			return attribute.Val
		}
	}

	return ""
}

func isWeb(address string) bool {
	lower := strings.ToLower(address)

	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

type Mode string

const (
	// AddMissing leaves tags a link already has alone.
	AddMissing Mode = "missing"
	Overwrite  Mode = "overwrite"
	Off        Mode = "off"
)

// Tags are the UTM tags a campaign's links carry.
type Tags struct {
	Mode     Mode   `json:"mode"`
	Source   string `json:"source"`
	Medium   string `json:"medium"`
	Campaign string `json:"campaign"`
	// Positions numbers the links in utm_content, to tell two links to the same page apart.
	Positions bool `json:"positions"`
	// Everywhere tags links to other people's sites too.
	Everywhere bool `json:"everywhere"`
}

var href = regexp.MustCompile(`(?i)(\shref\s*=\s*)("[^"]*"|'[^']*'|[^\s>"']+)`)

// Apply adds the tags to the links of an email's source. domains are the workspace's own: other sites' links stay as
// they are unless the tags go everywhere. It only touches the links it tags, so template code stays intact.
func (t Tags) Apply(source string, domains []string) string {
	if t.Mode == Off || t.Mode == "" {
		return source
	}
	var out strings.Builder
	position := 0
	tokens := html.NewTokenizer(strings.NewReader(source))
	for {
		kind := tokens.Next()
		raw := string(tokens.Raw())
		if kind == html.ErrorToken {
			out.WriteString(raw)
			return out.String()
		}
		if name, _ := tokens.TagName(); kind == html.StartTagToken && slices.Contains([]atom.Atom{atom.A, atom.Area}, atom.Lookup(name)) {
			raw = href.ReplaceAllStringFunc(raw, func(attribute string) string {
				parts := href.FindStringSubmatch(attribute)
				address := html.UnescapeString(strings.Trim(parts[2], `"'`))
				if !isWeb(address) || !t.Everywhere && !Ours(address, domains) {
					return attribute
				}
				position++

				return parts[1] + `"` + html.EscapeString(t.tag(address, position)) + `"`
			})
		}
		out.WriteString(raw)
	}
}

// Ours reports whether the address is at one of the domains or below it.
func Ours(address string, domains []string) bool {
	host := hostOf(address)

	return slices.ContainsFunc(domains, func(domain string) bool {
		return host == domain || strings.HasSuffix(host, "."+domain)
	})
}

// hostOf works on addresses with template code in them, which url.Parse refuses.
func hostOf(address string) string {
	_, rest, _ := strings.Cut(address, "://")
	host, _, _ := strings.Cut(rest+"/", "/")
	host, _, _ = strings.Cut(host, "?")
	host, _, _ = strings.Cut(host, "#")
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	host, _, _ = strings.Cut(host, ":")

	return strings.ToLower(host)
}

// tag edits the query as text, so the order, the escaping and any template code of the original stay.
func (t Tags) tag(address string, position int) string {
	address, fragment, hasFragment := strings.Cut(address, "#")
	path, query, _ := strings.Cut(address, "?")
	pairs := strings.FieldsFunc(query, func(r rune) bool { return r == '&' })
	for _, tag := range [][2]string{
		{"utm_source", t.Source}, {"utm_medium", t.Medium}, {"utm_campaign", t.Campaign}, {"utm_content", t.content(position)},
	} {
		if tag[1] == "" {
			continue
		}
		has := func(pair string) bool { return keyOf(pair) == tag[0] }
		if slices.ContainsFunc(pairs, has) {
			if t.Mode == AddMissing {
				continue
			}
			pairs = slices.DeleteFunc(pairs, has)
		}
		pairs = append(pairs, tag[0]+"="+url.QueryEscape(tag[1]))
	}
	if len(pairs) > 0 {
		path += "?" + strings.Join(pairs, "&")
	}
	if hasFragment {
		path += "#" + fragment
	}

	return path
}

func (t Tags) content(position int) string {
	if !t.Positions {
		return ""
	}

	return "link-" + strconv.Itoa(position)
}

func keyOf(pair string) string {
	key, _, _ := strings.Cut(pair, "=")

	return strings.ToLower(key)
}

// Notes are what's off about the UTM tags already in the links, in words.
func Notes(found []Link) []string {
	notes := []string{}
	campaigns := map[string]bool{}
	for _, link := range found {
		parsed, err := url.Parse(link.URL)
		if err != nil || link.Image {
			continue
		}
		for key, values := range parsed.Query() {
			if len(values) > 1 && strings.HasPrefix(strings.ToLower(key), "utm_") {
				notes = append(notes, link.URL+" has "+key+" more than once.")
			}
		}
		if name := parsed.Query().Get("utm_campaign"); name != "" {
			campaigns[name] = true
		}
	}
	if len(campaigns) > 1 {
		notes = append(notes, "Links carry "+strconv.Itoa(len(campaigns))+" different utm_campaign names, so reports split them.")
	}

	return notes
}
