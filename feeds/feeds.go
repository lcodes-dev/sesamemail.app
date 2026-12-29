// Package feeds reads the RSS and Atom feeds lists get their newsletters from.
package feeds

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"app/outbound"
)

const (
	maxBody      = 5 << 20
	excerptWords = 60
)

// Feed is what a site has published lately, newest first.
type Feed struct {
	// URL is where it was found, which can differ from the address somebody typed.
	URL   string
	Title string
	Items []Item
}

type Item struct {
	// Key tells the item apart from the feed's others, even after its title changes.
	Key       string
	Title     string
	Link      string
	Excerpt   string
	Image     string
	Published time.Time
}

// Unreadable is why an address gives no feed, for the person who typed it.
type Unreadable string

func (u Unreadable) Error() string { return string(u) }

// Read gets the feed at an address, or the one a web page there points to.
func Read(ctx context.Context, client *httpclient.Client, address string) (Feed, error) {
	page, err := get(ctx, client, address)
	if err != nil {
		return Feed{}, err
	}
	if feed, err := parse(page); err == nil {
		return feed, nil
	}
	found := advertised(page)
	if found == "" {
		return Feed{}, Unreadable("There’s no RSS feed at that address.")
	}
	if page, err = get(ctx, client, found); err != nil {
		return Feed{}, err
	}
	feed, err := parse(page)
	if err != nil {
		return Feed{}, Unreadable("There’s no RSS feed at that address.")
	}

	return feed, nil
}

func get(ctx context.Context, client *httpclient.Client, address string) (outbound.Page, error) {
	page, err := outbound.Get(ctx, client, address, maxBody)
	if err != nil {
		return page, Unreadable("The site didn’t answer.")
	}
	if page.Status != http.StatusOK {
		return page, Unreadable("The site answered “" + http.StatusText(page.Status) + "”.")
	}

	return page, nil
}

type document struct {
	Channel struct {
		Title []string `xml:"title"`
		Items []entry  `xml:"item"`
	} `xml:"channel"`
	Items   []entry  `xml:"item"`
	Title   []string `xml:"title"`
	Entries []entry  `xml:"entry"`
}

// entry covers both an RSS item and an Atom entry.
type entry struct {
	Title       []string `xml:"title"`
	Links       []link   `xml:"link"`
	GUID        string   `xml:"guid"`
	ID          string   `xml:"id"`
	Description string   `xml:"description"`
	Encoded     string   `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	Summary     text     `xml:"summary"`
	Content     []text   `xml:"http://www.w3.org/2005/Atom content"`
	PubDate     string   `xml:"pubDate"`
	Date        string   `xml:"http://purl.org/dc/elements/1.1/ date"`
	Published   string   `xml:"published"`
	Updated     string   `xml:"updated"`
	Enclosures  []media  `xml:"enclosure"`
	Media       []media  `xml:"http://search.yahoo.com/mrss/ content"`
	Thumbnails  []media  `xml:"http://search.yahoo.com/mrss/ thumbnail"`
}

type link struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Text string `xml:",chardata"`
}

type text struct {
	Text  string `xml:",chardata"`
	Inner string `xml:",innerxml"`
	Type  string `xml:"type,attr"`
}

type media struct {
	URL    string `xml:"url,attr"`
	Type   string `xml:"type,attr"`
	Medium string `xml:"medium,attr"`
}

func parse(page outbound.Page) (Feed, error) {
	decoder := xml.NewDecoder(bytes.NewReader(page.Body))
	decoder.Strict = false
	decoder.Entity = xml.HTMLEntity
	decoder.CharsetReader = charset.NewReaderLabel
	var root document
	if err := decoder.Decode(&root); err != nil {
		return Feed{}, err
	}
	entries := slices.Concat(root.Channel.Items, root.Items, root.Entries)
	title := first(append(root.Channel.Title, root.Title...))
	if title == "" && len(entries) == 0 {
		return Feed{}, errors.New("not a feed")
	}
	base, err := url.Parse(page.URL)
	if err != nil {
		return Feed{}, err
	}
	if title == "" {
		title = base.Hostname()
	}
	feed := Feed{URL: page.URL, Title: title}
	for _, entry := range entries {
		if item, ok := entry.item(base); ok {
			feed.Items = append(feed.Items, item)
		}
	}
	slices.SortStableFunc(feed.Items, func(a, b Item) int { return b.Published.Compare(a.Published) })

	return feed, nil
}

func (e entry) item(base *url.URL) (Item, bool) {
	item := Item{Title: strings.Join(strings.Fields(plain(first(e.Title))), " "), Published: moment(e.PubDate, e.Published, e.Date, e.Updated)}
	for _, link := range e.Links {
		if link.Rel == "" || link.Rel == "alternate" {
			if item.Link = resolve(base, first([]string{link.Href, link.Text})); item.Link != "" {
				break
			}
		}
	}
	item.Key = first([]string{e.GUID, e.ID, item.Link})
	if item.Link == "" || item.Title == "" {
		return item, false
	}
	bodies := []string{e.Description, e.Summary.source(), e.Encoded}
	for _, content := range e.Content {
		bodies = append(bodies, content.source())
	}
	item.Excerpt = excerpt(plain(first(bodies)))
	for _, media := range slices.Concat(e.Thumbnails, e.Media, e.Enclosures) {
		if item.Image == "" && (strings.HasPrefix(media.Type, "image/") || media.Medium == "image" || media.Type == "" && media.Medium == "") {
			item.Image = secure(resolve(base, media.URL))
		}
	}
	for _, body := range bodies {
		if item.Image == "" {
			item.Image = secure(resolve(base, firstImage(body)))
		}
	}

	return item, true
}

// source is the HTML of an Atom text, which is markup of its own when it's XHTML and escaped otherwise.
func (t text) source() string {
	if t.Type == "xhtml" {
		return t.Inner
	}

	return t.Text
}

func first(values []string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}

	return ""
}

func resolve(base *url.URL, address string) string {
	if address == "" {
		return ""
	}
	found, err := base.Parse(address)
	if err != nil || found.Scheme != "http" && found.Scheme != "https" {
		return ""
	}

	return found.String()
}

// secure keeps only what email clients load.
func secure(address string) string {
	if strings.HasPrefix(address, "https://") {
		return address
	}

	return ""
}

func moment(values ...string) time.Time {
	for _, value := range values {
		value = strings.TrimSpace(value)
		for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "2 Jan 2006 15:04:05 -0700", time.DateOnly} {
			if at, err := time.Parse(layout, value); err == nil {
				return at
			}
		}
	}

	return time.Time{}
}

func plain(source string) string {
	var out strings.Builder
	hidden := 0
	for tokens := html.NewTokenizer(strings.NewReader(source)); ; {
		switch tokens.Next() {
		case html.ErrorToken:
			return html.UnescapeString(out.String())
		case html.TextToken:
			if hidden == 0 {
				out.Write(tokens.Text())
			}
		case html.StartTagToken:
			if name, _ := tokens.TagName(); atom.Lookup(name) == atom.Script || atom.Lookup(name) == atom.Style {
				hidden++
			}
			out.WriteByte(' ')
		case html.EndTagToken:
			if name, _ := tokens.TagName(); hidden > 0 && (atom.Lookup(name) == atom.Script || atom.Lookup(name) == atom.Style) {
				hidden--
			}
			out.WriteByte(' ')
		}
	}
}

func excerpt(text string) string {
	words := strings.Fields(html.UnescapeString(text))
	if len(words) <= excerptWords {
		return strings.Join(words, " ")
	}

	return strings.TrimRight(strings.Join(words[:excerptWords], " "), ".,;:") + "…"
}

func firstImage(source string) string {
	return attribute(source, atom.Img, "src", func(map[string]string) bool { return true })
}

// advertised is the feed a web page names in its head.
func advertised(page outbound.Page) string {
	base, err := url.Parse(page.URL)
	if err != nil {
		return ""
	}

	return resolve(base, attribute(string(page.Body), atom.Link, "href", func(attributes map[string]string) bool {
		return attributes["type"] == "application/rss+xml" || attributes["type"] == "application/atom+xml"
	}))
}

func attribute(source string, tag atom.Atom, key string, fits func(map[string]string) bool) string {
	for tokens := html.NewTokenizer(strings.NewReader(source)); ; {
		switch tokens.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokens.Token()
			if token.DataAtom != tag {
				continue
			}
			attributes := map[string]string{}
			for _, attribute := range token.Attr {
				attributes[attribute.Key] = attribute.Val
			}
			if fits(attributes) && attributes[key] != "" {
				return attributes[key]
			}
		}
	}
}
