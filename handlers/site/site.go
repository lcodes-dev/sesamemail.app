// Package site is the public website of hosted Sesame: the landing page for guests, the product, pricing and legal
// pages, and the newsletter form. Self-hosted Sesame has none of it.
package site

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/models"
	"app/services"
)

const siteName = "Sesame Mail"

// OGImage is the default 1200x630 social preview image for public pages.
var OGImage = head.Image{
	URL:    "/og-image.png",
	Alt:    "Sesame Mail — all your email, on your own AWS",
	Width:  1200,
	Height: 630,
}

// Home is the landing page, for everyone. Self-hosted Sesame has no public site, so there it opens the app.
func Home(r *web.Request) *web.Response {
	if !services.From(r).Sesame.SaasEnabled {
		if models.CurrentUser(r) != nil {
			return dashboard.Home{}.Show(r)
		}

		return web.RedirectRoute("login")
	}

	root := AppRoot(r)
	head.Merge(r, HeadFor(
		r,
		"Sesame Mail: all your email, on your own AWS",
		"Transactional email, a shared inbox and marketing campaigns, sent through your own Amazon SES account. You pay AWS for sending and Sesame one flat fee.",
		jsonld.WebSite{Name: siteName, URL: root + "/"},
		jsonld.Organization{Name: siteName, URL: root + "/", Logo: root + "/favicon.svg"},
		SoftwareApplicationSchema(root),
	))

	return inertia.Render("site/Home")
}

// Page renders a public marketing or legal Inertia page with full SEO metadata and JSON-LD schemas.
func Page(component, title, description, crumb string, extraSchemas ...func(root string) head.Schema) web.Handler {
	return func(r *web.Request) *web.Response {
		root := AppRoot(r)
		pageURL := root + r.URL.EscapedPath()
		schemas := []head.Schema{
			jsonld.WebPage{Name: title, Description: description, URL: pageURL},
			jsonld.Breadcrumbs{
				{Name: "Home", URL: root + "/"},
				{Name: crumb, URL: pageURL},
			},
		}
		for _, build := range extraSchemas {
			schemas = append(schemas, build(root))
		}

		head.Merge(r, HeadFor(r, title, description, schemas...))

		return inertia.Render(component)
	}
}

// HeadFor returns a public page's title, description, canonical link, social card tags, and JSON-LD schemas.
func HeadFor(r *web.Request, title, description string, schemas ...head.Schema) head.Head {
	return head.Head{
		Title:         title,
		TitleTemplate: "%s",
		Description:   description,
		Canonical:     head.CurrentURL(),
		Type:          "website",
		SiteName:      siteName,
		Images:        []head.Image{OGImage},
		TwitterCard:   "summary_large_image",
		Meta: map[string]string{
			"og:url": AppRoot(r) + r.URL.EscapedPath(),
		},
		Schemas: schemas,
	}
}

// SoftwareApplicationSchema returns schema.org SoftwareApplication structured data for Sesame Mail.
func SoftwareApplicationSchema(root string) head.Schema {
	return jsonld.Thing{
		"@type":               "SoftwareApplication",
		"name":                siteName,
		"applicationCategory": "BusinessApplication",
		"operatingSystem":     "Web",
		"description":         "Transactional email, a shared inbox and marketing campaigns, sent through your own Amazon SES account.",
		"url":                 root + "/",
		"offers": map[string]any{
			"@type":         "AggregateOffer",
			"lowPrice":      "5",
			"highPrice":     "30",
			"priceCurrency": "USD",
			"offerCount":    4,
		},
	}
}

// AppRoot returns the request's base URL without a trailing slash, falling back to APP_URL or the production domain.
func AppRoot(r *web.Request) string {
	if root := strings.TrimRight(r.Root(), "/"); root != "" {
		return root
	}
	if root := strings.TrimRight(config.From(r).App.URL, "/"); root != "" {
		return root
	}

	return "https://sesamemail.app"
}
