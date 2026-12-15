package routes

import (
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"

	"app/handlers/site"
)

// siteRoutes are hosted Sesame's public pages. The landing page is site.Home, at "/".
func siteRoutes(route *routing.Router) {
	route.Inertia("/send", "site/Send").WithHead(site.Head(
		"Send: transactional email on your own Amazon SES · Sesame Mail",
		"Send transactional email through your own Amazon SES account, with templates, an events log and the guardrails that keep your sending healthy.",
	))
	route.Inertia("/inbox", "site/Inbox").WithHead(site.Head(
		"Inbox: a shared inbox for your team · Sesame Mail",
		"Answer the email your customers send to support@ and hello@ together, in a shared inbox that receives through your own Amazon SES.",
	))
	route.Inertia("/marketing", "site/Marketing").WithHead(site.Head(
		"Marketing: lists, signup forms and campaigns · Sesame Mail",
		"Grow lists with double opt-in forms, import contacts, and send campaigns through your own Amazon SES account.",
	))
	route.Inertia("/pricing", "site/Pricing").WithHead(site.Head(
		"Pricing · Sesame Mail",
		"One flat monthly fee for Sesame, and you pay AWS directly for sending. Try it free for 7 days, no card needed.",
	))
	route.Inertia("/aws", "site/Aws").WithHead(site.Head(
		"Bring your own AWS · Sesame Mail",
		"Sesame sends through your own Amazon SES account, with a role you create in one click and can remove anytime.",
	))
	route.Inertia("/developers", "site/Developers").WithHead(site.Head(
		"Developers: REST API and MCP server · Sesame Mail",
		"Send email, sync contacts and manage lists over a plain REST API with Bearer API keys, or let Claude and Codex do it through the MCP server.",
	))
	route.Inertia("/terms", "site/Terms").WithHead(site.Head("Terms of service · Sesame Mail", "The terms for using Sesame Mail."))
	route.Inertia("/privacy", "site/Privacy").WithHead(site.Head("Privacy policy · Sesame Mail", "What personal data Sesame Mail keeps, why, and for how long."))
	route.Inertia("/acceptable-use", "site/AcceptableUse").WithHead(site.Head(
		"Acceptable use policy · Sesame Mail",
		"What you may and may not send with Sesame Mail.",
	))

	route.Post("/newsletter-subscriptions", site.NewsletterSubscriptions{}.Store).
		Middleware(middleware.Throttle{Limit: rate.PerHour(10), Bucket: "newsletter-subscriptions"})
}
