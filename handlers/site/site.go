// Package site is the public website of hosted Sesame: the landing page for guests, the product, pricing and legal
// pages, and the newsletter form. Self-hosted Sesame has none of it.
package site

import (
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/models"
	"app/services"
)

// Home is the landing page for guests. Signed-in people, and everyone on self-hosted Sesame, get the app instead.
func Home(r *web.Request) *web.Response {
	if models.CurrentUser(r) != nil {
		return dashboard.Home{}.Show(r)
	}
	if !services.From(r).Sesame.SaasEnabled {
		return web.RedirectRoute("login")
	}
	head.Merge(r, Head(
		"Sesame Mail: all your email, on your own AWS",
		"Transactional email, a shared inbox and marketing campaigns, sent through your own Amazon SES account. You pay AWS for sending and Sesame one flat fee.",
	))

	return inertia.Render("site/Home")
}

// Head is a public page's title, as written, its description and its social tags.
func Head(title, description string) head.Head {
	return head.Head{
		Title:         title,
		TitleTemplate: "%s",
		Description:   description,
		Canonical:     head.CurrentURL(),
		Type:          "website",
		SiteName:      "Sesame Mail",
		TwitterCard:   "summary",
	}
}
