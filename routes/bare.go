package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"

	"app/access"
	"app/handlers/awsconnections"
	"app/handlers/oauth/clients"
	"app/handlers/oauth/metadata"
	"app/handlers/oauth/tokens"
	"app/handlers/public"
	"app/handlers/site"
	"app/handlers/subscriptions"
	"app/handlers/templates"
	"app/mcp"
)

// Bare routes skip sessions and CSRF: sign-up forms are posted from customers' own sites, the templates are plain public downloads, one-click unsubscribes come from
// mailbox providers, Creem signs its own webhooks, and shared previews are for people without an account.
func Bare(route *routing.Router, cfg *config.Config) {
	mailgunRoutes(route)
	route.Get("/robots.txt", site.Robots)
	route.Middleware(access.Saas{}).Get("/sitemap.xml", site.Sitemap)
	route.Get("/aws/iam-policy.json", awsconnections.Templates{}.IAMPolicy)
	route.Get("/aws/cloudformation.yaml", awsconnections.Templates{}.CloudFormation)
	route.Post("/webhooks/creem", subscriptions.CreemWebhooks{}.Store)
	route.Post("/webhooks/ses/events/{connection_region}", awsconnections.EventsWebhook{}.Store).Name("webhooks.ses.events")
	route.Post("/webhooks/ses/inbound/{connection_region}", awsconnections.InboundWebhook{}.Store).Name("webhooks.ses.inbound")
	route.Post("/webhooks/aws/onboarding", awsconnections.OnboardingWebhook{}.Store).Name("webhooks.aws.onboarding")
	route.Middleware(middleware.Throttle{Limit: rate.PerMinute(5), And: []rate.Limit{rate.PerHour(30)}, Bucket: "signups"}).
		Post("/f/{signup_form}", public.EmbeddedSignups{}.Store)
	route.Options("/f/{signup_form}", public.EmbeddedSignups{}.Options)
	route.Get("/a/{archive}/feed", public.Archives{}.Feed).Name("archives.feed")
	route.Get("/a/{archive}/{campaign}", public.Archives{}.Show)
	route.Middleware(middleware.ValidateSignature{}).Group(func(route *routing.Router) {
		route.Post("/u/relayed/{workspace}", public.RelayedUnsubscribes{}.Store)
		route.Post("/u/{contact}/{contact_list}", public.Unsubscribes{}.Store)
		route.Get("/preview/s/{template_version}", templates.PreviewShares{}.Show).Name("preview-shares.show")
	})
	route.Get("/.well-known/oauth-protected-resource", metadata.ProtectedResource)
	route.Get("/.well-known/oauth-protected-resource/mcp", metadata.ProtectedResource)
	route.Get("/.well-known/oauth-authorization-server", metadata.AuthorizationServer)
	route.Middleware(middleware.Throttle{Limit: rate.PerMinute(10), Bucket: "oauth-register"}).Post("/oauth/register", clients.Store).Name("oauth.register")
	route.Middleware(middleware.Throttle{Limit: rate.PerMinute(60), Bucket: "oauth-token"}).Post("/oauth/token", tokens.Store).Name("oauth.token")
	route.Middleware(access.OAuthChallenge{}, auth.Via(access.MCPToken)).Handle("/mcp", mcp.Handler())
}
