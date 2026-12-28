package site

import (
	"bytes"
	"encoding/xml"
	"strings"

	"go.laravel.com/web"

	"app/services"
)

var sitemapPaths = []string{
	"/",
	"/send",
	"/inbox",
	"/marketing",
	"/pricing",
	"/aws",
	"/developers",
	"/docs/api",
	"/self-hosting",
	"/terms",
	"/privacy",
}

// Robots serves /robots.txt: self-hosted installs disallow crawling completely; hosted Sesame disallows
// private app, auth, and signed-action paths and advertises the XML sitemap.
func Robots(r *web.Request) *web.Response {
	if !services.From(r).Sesame.SaasEnabled {
		return web.Text("User-agent: *\nAllow: /a/\nDisallow: /\n")
	}

	var b strings.Builder
	b.WriteString("User-agent: *\n")
	b.WriteString("Allow: /\n")
	for _, path := range []string{
		"/w/",
		"/admin/",
		"/overview",
		"/setup",
		"/verify-email",
		"/forgot-password",
		"/reset-password/",
		"/password-resets/",
		"/invitations/",
		"/c/",
		"/u/",
		"/p/",
		"/preview/",
		"/oauth/",
		"/v1/",
		"/mcp",
	} {
		b.WriteString("Disallow: ")
		b.WriteString(path)
		b.WriteByte('\n')
	}
	b.WriteString("\nSitemap: ")
	b.WriteString(AppRoot(r))
	b.WriteString("/sitemap.xml\n")

	return web.Text(b.String())
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc string `xml:"loc"`
}

// Sitemap serves /sitemap.xml with all public, indexable pages of the hosted site.
func Sitemap(r *web.Request) *web.Response {
	root := AppRoot(r)
	urlSet := sitemapURLSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  make([]sitemapURL, len(sitemapPaths)),
	}
	for i, path := range sitemapPaths {
		urlSet.URLs[i] = sitemapURL{Loc: root + path}
	}

	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(urlSet); err != nil {
		return web.Fail(err)
	}
	buf.WriteByte('\n')

	return web.Text(buf.String()).WithHeader("Content-Type", "application/xml; charset=utf-8")
}
