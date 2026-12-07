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
	"app/handlers/admin/impersonation"
	"app/handlers/admin/limitrequestdecisions"
	adminlimitrequests "app/handlers/admin/limitrequests"
	"app/handlers/admin/operatoracceptances"
	"app/handlers/admin/overview"
	adminsettings "app/handlers/admin/settings"
	"app/handlers/admin/tenantpauses"
	"app/handlers/admin/tenantquotas"
	"app/handlers/admin/tenants"
	"app/handlers/admin/tenantsuspensions"
	"app/handlers/aiconnections"
	"app/handlers/apidocs"
	"app/handlers/apikeys"
	"app/handlers/awsconnections"
	"app/handlers/awsconnectionverifications"
	"app/handlers/awssettings"
	"app/handlers/billingportals"
	"app/handlers/campaigncancellations"
	"app/handlers/campaigndiscards"
	"app/handlers/campaignlaunches"
	"app/handlers/campaignpauses"
	"app/handlers/campaignretries"
	"app/handlers/campaigns"
	"app/handlers/checkouts"
	"app/handlers/confirmations"
	"app/handlers/connectionregions"
	"app/handlers/contactimports"
	"app/handlers/contactlists"
	"app/handlers/dashboard"
	"app/handlers/developers"
	"app/handlers/dnschecks"
	"app/handlers/events"
	"app/handlers/home"
	"app/handlers/identities"
	"app/handlers/identityresends"
	"app/handlers/identitytestsends"
	"app/handlers/invitations"
	"app/handlers/limitrequests"
	"app/handlers/listcontacts"
	"app/handlers/memberships"
	"app/handlers/oauth/authorizations"
	"app/handlers/passwordresets"
	"app/handlers/preferences"
	"app/handlers/previewshares"
	"app/handlers/productionaccessrequests"
	"app/handlers/senders"
	"app/handlers/sendinglimits"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/setup"
	"app/handlers/signedpasswordresets"
	"app/handlers/suppressions"
	"app/handlers/templateapprovals"
	"app/handlers/templateassets"
	"app/handlers/templates"
	"app/handlers/templatetestsends"
	"app/handlers/unsubscribes"
	"app/handlers/webhookretries"
	"app/handlers/webhooks"
	"app/handlers/webhooksecretrotations"
	"app/handlers/webhooktests"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(access.SetupPending{}).Group(func(route *routing.Router) {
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

		route.Prefix("/w/{workspace}").Middleware(access.Member{}).Group(func(route *routing.Router) {
			route.Get("/", dashboard.Show).Name("dashboard.show")

			route.Resource("aws-connections", routing.Resource{
				Create: awsconnections.Create,
				Store:  awsconnections.Store,
				Show:   awsconnections.Show,
			})
			route.Prefix("/aws-connections/{aws_connection}").Name("aws-connections.").Resource("verifications", routing.Resource{
				Store: awsconnectionverifications.Store,
			})
			route.Resource("connection-regions", routing.Resource{Store: connectionregions.Store})
			route.Resource("production-access-requests", routing.Resource{Store: productionaccessrequests.Store})
			route.Redirect("/regions", "/w/{workspace}/settings")

			route.Singleton("settings", routing.Singleton{Show: settings.Show})
			route.Get("/settings/aws", awssettings.Show).Name("settings.aws")
			route.Resource("memberships", routing.Resource{
				Store:   memberships.Store,
				Update:  memberships.Update,
				Destroy: memberships.Destroy,
			})
			route.Resource("checkouts", routing.Resource{Store: checkouts.Store})
			route.Resource("billing-portals", routing.Resource{Store: billingportals.Store})

			route.Resource("identities", routing.Resource{
				Index:   identities.Index,
				Show:    identities.Show,
				Store:   identities.Store,
				Destroy: identities.Destroy,
			})
			route.Prefix("/identities/{identity}").Name("identities.").Group(func(route *routing.Router) {
				route.Resource("dns-checks", routing.Resource{Store: dnschecks.Store})
				route.Resource("resends", routing.Resource{Store: identityresends.Store})
				route.Resource("senders", routing.Resource{Store: senders.Store, Destroy: senders.Destroy})
				route.Resource("test-sends", routing.Resource{Store: identitytestsends.Store})
			})

			route.Singleton("developers", routing.Singleton{Show: developers.Show})
			route.Redirect("/direct-sending", "/w/{workspace}/developers")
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
			route.Redirect("/ai-connections", "/w/{workspace}/developers")
			route.Resource("ai-connections", routing.Resource{Destroy: aiconnections.Destroy})

			route.Resource("events", routing.Resource{Index: events.Index})
			route.Resource("webhooks", routing.Resource{
				Index:   webhooks.Index,
				Store:   webhooks.Store,
				Update:  webhooks.Update,
				Destroy: webhooks.Destroy,
			})
			route.Prefix("/webhooks/{webhook}").Name("webhooks.").Group(func(route *routing.Router) {
				route.Resource("tests", routing.Resource{Store: webhooktests.Store})
				route.Resource("retries", routing.Resource{Store: webhookretries.Store})
			})
			route.Resource("webhook-secret-rotations", routing.Resource{Store: webhooksecretrotations.Store})

			route.Resource("suppressions", routing.Resource{
				Index:   suppressions.Index,
				Store:   suppressions.Store,
				Destroy: suppressions.Destroy,
			})
			route.Resource("contact-lists", routing.Resource{
				Index:   contactlists.Index,
				Show:    contactlists.Show,
				Store:   contactlists.Store,
				Update:  contactlists.Update,
				Destroy: contactlists.Destroy,
			})
			route.Prefix("/contact-lists/{contact_list}").Name("contact-lists.").Group(func(route *routing.Router) {
				route.Resource("contacts", routing.Resource{Store: listcontacts.Store, Destroy: listcontacts.Destroy})
				route.Resource("contact-imports", routing.Resource{Store: contactimports.Store})
			})

			route.Resource("templates", routing.Resource{
				Index:   templates.Index,
				Show:    templates.Show,
				Store:   templates.Store,
				Update:  templates.Update,
				Destroy: templates.Destroy,
			})
			route.Prefix("/templates/{template}").Name("templates.").Group(func(route *routing.Router) {
				route.Resource("approvals", routing.Resource{Store: templateapprovals.Store})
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
			route.Prefix("/campaigns/{campaign}").Name("campaigns.").Group(func(route *routing.Router) {
				route.Resource("launches", routing.Resource{Store: campaignlaunches.Store})
				route.Singleton("pause", routing.Singleton{Store: campaignpauses.Store, Destroy: campaignpauses.Destroy})
				route.Resource("cancellations", routing.Resource{Store: campaigncancellations.Store})
				route.Resource("retries", routing.Resource{Store: campaignretries.Store})
				route.Resource("discards", routing.Resource{Store: campaigndiscards.Store})
			})

			route.Singleton("sending-limits", routing.Singleton{Show: sendinglimits.Show})
			route.Resource("limit-requests", routing.Resource{Store: limitrequests.Store})
		})

		route.Prefix("/admin").Name("admin.").Middleware(access.PlatformStaff{}).Group(func(route *routing.Router) {
			route.Get("/", overview.Show).Name("overview")
			route.Singleton("settings", routing.Singleton{Show: adminsettings.Show})
			route.Redirect("/platform-connection", "/admin/settings")
			route.Redirect("/ingest", "/admin/settings")
			route.Resource("operator-acceptances", routing.Resource{Store: operatoracceptances.Store})
			route.Resource("dead-letter-replays", routing.Resource{Store: deadletterreplays.Store})

			route.Resource("tenants", routing.Resource{
				Index:     tenants.Index,
				Store:     tenants.Store,
				Show:      tenants.Show,
				Parameter: "workspace",
			})
			route.Prefix("/tenants/{workspace}").Name("tenants.").Group(func(route *routing.Router) {
				route.Singleton("pause", routing.Singleton{Store: tenantpauses.Store, Destroy: tenantpauses.Destroy})
				route.Singleton("suspension", routing.Singleton{Store: tenantsuspensions.Store, Destroy: tenantsuspensions.Destroy})
				route.Resource("quotas", routing.Resource{Store: tenantquotas.Store})
				route.Singleton("impersonation", routing.Singleton{Store: impersonation.Store})
			})
			route.Singleton("impersonation", routing.Singleton{Destroy: impersonation.Destroy})

			route.Resource("limit-requests", routing.Resource{Index: adminlimitrequests.Index})
			route.Prefix("/limit-requests/{limit_request}").Name("limit-requests.").Resource("decisions", routing.Resource{
				Store: limitrequestdecisions.Store,
			})
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
