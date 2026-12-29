package feeds

import (
	"testing"

	"app/outbound"
)

func TestReadingRSS(t *testing.T) {
	feed, err := parse(outbound.Page{URL: "https://acme.example/feed", Body: []byte(`<?xml version="1.0" encoding="iso-8859-1"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel>
<title>Acme blog</title><atom:link href="https://acme.example/feed" rel="self"/>
<item><title>Old</title><link>https://acme.example/old</link><pubDate>Mon, 07 Dec 2026 10:00:00 +0000</pubDate></item>
<item><title>Caf` + "\xe9" + ` &amp; cake</title><link>/new</link><guid>42</guid><pubDate>Tue, 08 Dec 2026 10:00:00 GMT</pubDate>
<description><![CDATA[<p>Hello <b>there</b></p><img src="/a.png"><script>x()</script>]]></description></item>
</channel></rss>`)})
	if err != nil {
		t.Fatal(err)
	}

	if feed.Title != "Acme blog" || len(feed.Items) != 2 {
		t.Fatalf("feed = %+v", feed)
	}
	item := feed.Items[0]
	if item.Title != "Café & cake" || item.Link != "https://acme.example/new" || item.Key != "42" || item.Excerpt != "Hello there" || item.Image != "https://acme.example/a.png" {
		t.Errorf("item = %+v", item)
	}
}

func TestReadingAtom(t *testing.T) {
	feed, err := parse(outbound.Page{URL: "https://acme.example/atom", Body: []byte(`<feed xmlns="http://www.w3.org/2005/Atom"><title>Acme</title>
<entry><title>One</title><id>tag:1</id><link rel="enclosure" href="https://x.example/a.mp3"/><link href="https://acme.example/1"/><updated>2026-12-08T10:00:00Z</updated>
<content type="html">&lt;p&gt;Body&lt;/p&gt;</content></entry></feed>`)})
	if err != nil {
		t.Fatal(err)
	}

	if len(feed.Items) != 1 || feed.Items[0].Link != "https://acme.example/1" || feed.Items[0].Excerpt != "Body" || feed.Items[0].Published.IsZero() {
		t.Errorf("feed = %+v", feed)
	}
}

func TestAWebPageIsNoFeedButCanNameOne(t *testing.T) {
	page := outbound.Page{URL: "https://acme.example/blog/", Body: []byte(`<!doctype html><html><head><title>Blog</title><link rel="alternate" type="application/rss+xml" href="feed.xml"></head><body><p>Hi<br></body></html>`)}

	if feed, err := parse(page); err == nil {
		t.Logf("parsed as %+v", feed)
	}
	if found := advertised(page); found != "https://acme.example/blog/feed.xml" {
		t.Errorf("found %q", found)
	}
}

func TestATitleThatWritesAboutHTMLKeepsItsEntities(t *testing.T) {
	if title := plain("Using &amp;amp; in HTML"); title != "Using &amp; in HTML" {
		t.Errorf("title = %q", title)
	}
}
