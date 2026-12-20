package routes

import (
	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"

	"app/handlers/site"
)

// siteRoutes are hosted Sesame's public pages. The landing page is site.Home, at "/".
func siteRoutes(route *routing.Router) {
	route.Get("/send", site.Page(
		"site/Send",
		"Send: transactional email on your own Amazon SES · Sesame Mail",
		"Send transactional email through your own Amazon SES account, with templates, an events log and the guardrails that keep your sending healthy.",
		"Send",
	))
	route.Get("/inbox", site.Page(
		"site/Inbox",
		"Inbox: a shared inbox for your team · Sesame Mail",
		"Answer the email your customers send to support@ and hello@ together, in a shared inbox that receives through your own Amazon SES.",
		"Inbox",
	))
	route.Get("/marketing", site.Page(
		"site/Marketing",
		"Marketing: lists, signup forms and campaigns · Sesame Mail",
		"Grow lists with double opt-in forms, import contacts, and send campaigns through your own Amazon SES account.",
		"Marketing",
	))
	route.Get("/pricing", site.Page(
		"site/Pricing",
		"Pricing · Sesame Mail",
		"One flat monthly fee for Sesame, and you pay AWS directly for sending. Try it free for 7 days, no card needed.",
		"Pricing",
		site.SoftwareApplicationSchema,
		func(string) head.Schema {
			return jsonld.FAQ{
				{
					Question: "Who handles billing and invoices?",
					Answer:   "Creem is our merchant of record. It takes the payment, sends your invoices and handles sales tax and VAT for you.",
				},
				{
					Question: "Can I cancel anytime?",
					Answer:   "Yes. Cancel from Settings whenever you like. Your plan stays active until the end of the period you have paid for.",
				},
				{
					Question: "What happens after the 7-day trial?",
					Answer:   "Sending and campaigns pause until you choose a plan. Your data is kept, so you pick up exactly where you left off.",
				},
				{
					Question: "Can I change plan later?",
					Answer:   "Yes. Add or remove Inbox and Marketing, move to Engage, or switch between monthly and yearly at any time.",
				},
				{
					Question: "Do I need my own AWS account?",
					Answer:   "Yes. Sesame only runs on your own Amazon SES account. Connect it in one click with a CloudFormation stack, or paste a Role ARN or access keys.",
				},
			}
		},
	))
	route.Get("/aws", site.Page(
		"site/Aws",
		"Bring your own AWS · Sesame Mail",
		"Sesame sends through your own Amazon SES account, with a role you create in one click and can remove anytime.",
		"Bring your own AWS",
	))
	route.Get("/developers", site.Page(
		"site/Developers",
		"Developers: REST API and MCP server · Sesame Mail",
		"Send email, sync contacts and manage lists over a plain REST API with Bearer API keys, or let Claude and Codex do it through the MCP server.",
		"Developers",
	))
	route.Get("/self-hosting", site.Page(
		"site/SelfHosting",
		"Self-host Sesame with Docker Compose · Sesame Mail",
		"Run Sesame Mail on your own server with one Docker Compose file, behind Coolify, nginx or any HTTPS reverse proxy.",
		"Self-hosting",
	))
	route.Get("/terms", site.Page(
		"site/Terms",
		"Terms of service · Sesame Mail",
		"The terms for using Sesame Mail.",
		"Terms of service",
	))
	route.Get("/privacy", site.Page(
		"site/Privacy",
		"Privacy policy · Sesame Mail",
		"What personal data Sesame Mail keeps, why, and for how long.",
		"Privacy policy",
	))

	route.Post("/newsletter-subscriptions", site.NewsletterSubscriptions{}.Store).
		Middleware(middleware.Throttle{Limit: rate.PerHour(10), Bucket: "newsletter-subscriptions"})
}
