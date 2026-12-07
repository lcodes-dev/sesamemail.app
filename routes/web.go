package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/accesstokens"
	"app/handlers/admin/deadletterreplays"
	adminimpersonation "app/handlers/admin/impersonation"
	adminlimitrequests "app/handlers/admin/limitrequests"
	"app/handlers/admin/limitrequests/decisions"
	"app/handlers/admin/operatoracceptances"
	"app/handlers/admin/overview"
	adminsettings "app/handlers/admin/settings"
	"app/handlers/admin/tenants"
	"app/handlers/admin/tenants/impersonation"
	"app/handlers/admin/tenants/pause"
	"app/handlers/admin/tenants/quotas"
	"app/handlers/admin/tenants/suspension"
	"app/handlers/aiconnections"
	"app/handlers/apidocs"
	"app/handlers/apikeys"
	"app/handlers/awsconnections"
	"app/handlers/awsconnections/verifications"
	"app/handlers/awssettings"
	"app/handlers/billingportals"
	"app/handlers/campaigns"
	"app/handlers/campaigns/cancellations"
	"app/handlers/campaigns/discards"
	"app/handlers/campaigns/launches"
	campaignpause "app/handlers/campaigns/pause"
	campaignretries "app/handlers/campaigns/retries"
	"app/handlers/checkouts"
	"app/handlers/confirmations"
	"app/handlers/connectionregions"
	"app/handlers/contactlists"
	"app/handlers/contactlists/contactimports"
	listcontacts "app/handlers/contactlists/contacts"
	"app/handlers/dashboard"
	"app/handlers/developers"
	"app/handlers/events"
	"app/handlers/home"
	"app/handlers/identities"
	"app/handlers/identities/dnschecks"
	"app/handlers/identities/resends"
	"app/handlers/identities/senders"
	"app/handlers/identities/testsends"
	"app/handlers/invitations"
	"app/handlers/limitrequests"
	"app/handlers/memberships"
	"app/handlers/oauth/authorizations"
	"app/handlers/passwordresets"
	"app/handlers/preferences"
	"app/handlers/productionaccessrequests"
	"app/handlers/sendinglimits"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/setup"
	"app/handlers/signedpasswordresets"
	"app/handlers/suppressions"
	"app/handlers/templateassets"
	"app/handlers/templates"
	"app/handlers/templates/approvals"
	"app/handlers/templates/previewshares"
	templatetestsends "app/handlers/templates/testsends"
	"app/handlers/unsubscribes"
	"app/handlers/webhooks"
	"app/handlers/webhooks/retries"
	"app/handlers/webhooks/secretrotations"
	webhooktests "app/handlers/webhooks/tests"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(web.MiddlewareFunc(access.SetupPending)).Group(func(route *routing.Router) {
		route.Get("/setup", setup.Create).Name("setup")
		route.Post("/setup", setup.Store)
	})

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
		route.Get("/forgot-password", passwordresets.Create)
		route.Post("/forgot-password", passwordresets.Store)
		route.Get("/reset-password/{token}", passwordresets.Edit).Name("password.reset")
		route.Post("/reset-password", passwordresets.Update)
	})

	route.Middleware(middleware.ValidateSignature{}).Group(func(route *routing.Router) {
		route.Get("/password-resets/{user}", signedpasswordresets.Edit).Name("password-resets.edit")
		route.Post("/password-resets/{user}", signedpasswordresets.Update)
		route.Get("/c/{contact}/{contact_list}", confirmations.Show).Name("confirmations.show")
		route.Post("/c/{contact}/{contact_list}", confirmations.Store)
		route.Get("/u/{contact}/{contact_list}", unsubscribes.Show).Name("unsubscribes.show")
		route.Get("/p/{contact}", preferences.Show).Name("preferences.show")
		route.Put("/p/{contact}", preferences.Update)
	})

	route.Get("/docs/api", apidocs.Show)
	route.Get("/invitations/{token}", invitations.Show).Name("invitations.show")
	route.Post("/invitations/{token}", invitations.Store)

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/", home.Show).Name("home")
		route.Delete("/logout", sessions.Destroy)
		route.Get("/oauth/authorize", authorizations.Create).Name("oauth.authorize")
		route.Post("/oauth/authorize", authorizations.Store)

		route.Prefix("/w/{workspace}").Middleware(web.MiddlewareFunc(access.Member)).Group(func(route *routing.Router) {
			route.Get("/", dashboard.Show).Name("dashboard.show")
			route.Resource("aws-connections", routing.Resource{
				Create: awsconnections.Create,
				Store:  awsconnections.Store,
				Show:   awsconnections.Show,
			})
			route.Post("/aws-connections/{aws_connection}/verifications", verifications.Store)
			route.Redirect("/regions", "/w/{workspace}/settings")
			route.Resource("production-access-requests", routing.Resource{Store: productionaccessrequests.Store})
			route.Get("/settings", settings.Show).Name("settings.show")
			route.Get("/settings/aws", awssettings.Show).Name("settings.aws")
			route.Resource("connection-regions", routing.Resource{Store: connectionregions.Store})
			route.Resource("checkouts", routing.Resource{Store: checkouts.Store})
			route.Resource("billing-portals", routing.Resource{Store: billingportals.Store})
			route.Resource("memberships", routing.Resource{
				Store:   memberships.Store,
				Update:  memberships.Update,
				Destroy: memberships.Destroy,
			})
			route.Resource("identities", routing.Resource{
				Index:   identities.Index,
				Show:    identities.Show,
				Store:   identities.Store,
				Destroy: identities.Destroy,
			})
			route.Prefix("/identities/{identity}").Group(func(route *routing.Router) {
				route.Post("/dns-checks", dnschecks.Store)
				route.Post("/resends", resends.Store)
				route.Post("/senders", senders.Store)
				route.Delete("/senders/{sender}", senders.Destroy)
				route.Post("/test-sends", testsends.Store)
			})
			route.Resource("api-keys", routing.Resource{
				Index:   apikeys.Index,
				Store:   apikeys.Store,
				Destroy: apikeys.Destroy,
			})
			route.Resource("access-tokens", routing.Resource{
				Index:   accesstokens.Index,
				Store:   accesstokens.Store,
				Destroy: accesstokens.Destroy,
			})
			route.Delete("/ai-connections/{ai_connection}", aiconnections.Destroy)
			route.Redirect("/ai-connections", "/w/{workspace}/developers")
			route.Get("/developers", developers.Show).Name("developers.show")
			route.Redirect("/direct-sending", "/w/{workspace}/developers")
			route.Resource("suppressions", routing.Resource{
				Index:   suppressions.Index,
				Store:   suppressions.Store,
				Destroy: suppressions.Destroy,
			})
			route.Resource("events", routing.Resource{Index: events.Index})
			route.Resource("webhooks", routing.Resource{
				Index:   webhooks.Index,
				Store:   webhooks.Store,
				Update:  webhooks.Update,
				Destroy: webhooks.Destroy,
			})
			route.Post("/webhooks/{webhook}/tests", webhooktests.Store)
			route.Post("/webhooks/{webhook}/retries", retries.Store)
			route.Post("/webhook-secret-rotations", secretrotations.Store)
			route.Resource("contact-lists", routing.Resource{
				Index:   contactlists.Index,
				Show:    contactlists.Show,
				Store:   contactlists.Store,
				Update:  contactlists.Update,
				Destroy: contactlists.Destroy,
			})
			route.Prefix("/contact-lists/{contact_list}").Name("contact-lists.").Resource("contacts", routing.Resource{
				Store:   listcontacts.Store,
				Destroy: listcontacts.Destroy,
			})
			route.Prefix("/contact-lists/{contact_list}").Name("contact-lists.").Resource("contact-imports", routing.Resource{
				Store: contactimports.Store,
			})
			route.Resource("templates", routing.Resource{
				Index:   templates.Index,
				Show:    templates.Show,
				Store:   templates.Store,
				Update:  templates.Update,
				Destroy: templates.Destroy,
			})
			route.Prefix("/templates/{template}").Name("templates.").Group(func(route *routing.Router) {
				route.Resource("approvals", routing.Resource{Store: approvals.Store})
				route.Resource("test-sends", routing.Resource{Store: templatetestsends.Store})
				route.Resource("preview-shares", routing.Resource{Store: previewshares.Store})
			})
			route.Resource("template-assets", routing.Resource{
				Store:   templateassets.Store,
				Destroy: templateassets.Destroy,
			})
			route.Resource("campaigns", routing.Resource{
				Index:   campaigns.Index,
				Show:    campaigns.Show,
				Store:   campaigns.Store,
				Update:  campaigns.Update,
				Destroy: campaigns.Destroy,
			})
			route.Prefix("/campaigns/{campaign}").Name("campaigns.").Resource("launches", routing.Resource{
				Store: launches.Store,
			})
			route.Prefix("/campaigns/{campaign}").Name("campaigns.").Resource("cancellations", routing.Resource{Store: cancellations.Store})
			route.Prefix("/campaigns/{campaign}").Name("campaigns.").Resource("retries", routing.Resource{Store: campaignretries.Store})
			route.Prefix("/campaigns/{campaign}").Name("campaigns.").Resource("discards", routing.Resource{Store: discards.Store})
			route.Post("/campaigns/{campaign}/pause", campaignpause.Store).Name("campaigns.pause.store")
			route.Delete("/campaigns/{campaign}/pause", campaignpause.Destroy).Name("campaigns.pause.destroy")
			route.Get("/sending-limits", sendinglimits.Show).Name("sending-limits.show")
			route.Resource("limit-requests", routing.Resource{Store: limitrequests.Store})
		})

		route.Prefix("/admin").Name("admin.").Middleware(web.MiddlewareFunc(access.PlatformStaff)).Group(func(route *routing.Router) {
			route.Get("/", overview.Show).Name("overview")
			route.Get("/settings", adminsettings.Show).Name("settings.show")
			route.Redirect("/platform-connection", "/admin/settings")
			route.Redirect("/ingest", "/admin/settings")
			route.Resource("operator-acceptances", routing.Resource{Store: operatoracceptances.Store})
			route.Resource("dead-letter-replays", routing.Resource{Store: deadletterreplays.Store})
			route.Resource("tenants", routing.Resource{Index: tenants.Index, Store: tenants.Store})
			route.Prefix("/tenants/{workspace}").Group(func(route *routing.Router) {
				route.Get("/", tenants.Show).Name("tenants.show")
				route.Post("/pause", pause.Store)
				route.Delete("/pause", pause.Destroy)
				route.Post("/suspension", suspension.Store)
				route.Delete("/suspension", suspension.Destroy)
				route.Post("/quotas", quotas.Store)
				route.Post("/impersonation", impersonation.Store)
			})
			route.Delete("/impersonation", adminimpersonation.Destroy)
			route.Resource("limit-requests", routing.Resource{Index: adminlimitrequests.Index})
			route.Post("/limit-requests/{limit_request}/decisions", decisions.Store)
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
