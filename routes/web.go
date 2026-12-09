package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/accesstokens"
	"app/handlers/admin/deadletterreplays"
	"app/handlers/admin/ingest"
	"app/handlers/admin/overview"
	"app/handlers/aiconnections"
	"app/handlers/apidocs"
	"app/handlers/apikeys"
	"app/handlers/awsconnections"
	"app/handlers/awsconnectionstacks"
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
	"app/handlers/conversationattachments"
	"app/handlers/conversationnotes"
	"app/handlers/conversationreplies"
	"app/handlers/conversations"
	"app/handlers/dashboard"
	"app/handlers/developers"
	"app/handlers/dnschecks"
	"app/handlers/emailverifications"
	"app/handlers/events"
	"app/handlers/forwardconfirmations"
	"app/handlers/home"
	"app/handlers/identities"
	"app/handlers/identityimports"
	"app/handlers/identityresends"
	"app/handlers/identitytestsends"
	"app/handlers/inboxes"
	"app/handlers/inboxforwards"
	"app/handlers/invitations"
	"app/handlers/listcontacts"
	"app/handlers/memberships"
	"app/handlers/oauth/authorizations"
	"app/handlers/passwordresets"
	"app/handlers/preferences"
	"app/handlers/previewshares"
	"app/handlers/productionaccessrequests"
	"app/handlers/receivings"
	"app/handlers/registrations"
	"app/handlers/savedreplies"
	"app/handlers/senders"
	"app/handlers/sendingpauses"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/setup"
	"app/handlers/signedpasswordresets"
	"app/handlers/subscription"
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
	"app/handlers/workspaces"
	"app/internal/access"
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

		route.Middleware(access.Saas{}).Group(func(route *routing.Router) {
			route.Get("/register", registrations.Create).Name("register")
			route.Post("/register", registrations.Store).
				Middleware(middleware.Throttle{Limit: rate.PerHour(10), Bucket: "registrations"})
		})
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

		route.Get("/verify-email", emailverifications.Create).Name("verification.notice")
		route.Post("/verify-email", emailverifications.Store).
			Middleware(middleware.Throttle{Limit: rate.PerMinute(6), Bucket: "verification-resend"})
		route.Get("/verify-email/{id}/{hash}", emailverifications.Show).Name("verification.verify").
			Middleware(middleware.Throttle{Limit: rate.PerMinute(6), Bucket: "verification-verify"})

		route.Middleware(access.Saas{}, auth.RequireVerifiedEmail{}).Group(func(route *routing.Router) {
			route.Resource("workspaces", routing.Resource{Create: workspaces.Create, Store: workspaces.Store})
		})

		route.Prefix("/w/{workspace}").Middleware(access.Member{}).Group(func(route *routing.Router) {
			route.Get("/", dashboard.Show).Name("dashboard.show")
			route.Singleton("sending-pause", routing.Singleton{Destroy: sendingpauses.Destroy})

			route.Resource("aws-connections", routing.Resource{
				Create: awsconnections.Create,
				Store:  awsconnections.Store,
				Show:   awsconnections.Show,
			})
			route.Post("/aws-connections/stacks", awsconnectionstacks.Store).Name("aws-connections.stacks.store")
			route.Delete("/aws-connections/stacks", awsconnectionstacks.Destroy).Name("aws-connections.stacks.destroy")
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
			route.Singleton("subscription", routing.Singleton{Update: subscription.Update})

			route.Get("/identity-imports", identityimports.Index).Name("identity-imports.index")
			route.Resource("identities", routing.Resource{
				Index:   identities.Index,
				Show:    identities.Show,
				Store:   identities.Store,
				Destroy: identities.Destroy,
			})
			route.Prefix("/identities/{identity}").Name("identities.").Group(func(route *routing.Router) {
				route.Resource("dns-checks", routing.Resource{Store: dnschecks.Store})
				route.Singleton("receiving", routing.Singleton{Store: receivings.Store})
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

			route.Middleware(access.Mailboxes{}).Group(func(route *routing.Router) {
				route.Resource("inboxes", routing.Resource{
					Index:   inboxes.Index,
					Show:    inboxes.Show,
					Store:   inboxes.Store,
					Edit:    inboxes.Edit,
					Update:  inboxes.Update,
					Destroy: inboxes.Destroy,
				})
				route.Prefix("/inboxes/{inbox}").Name("inboxes.").Group(func(route *routing.Router) {
					route.Singleton("forward", routing.Singleton{Store: inboxforwards.Store, Destroy: inboxforwards.Destroy})
					route.Singleton("forward-confirmation", routing.Singleton{Store: forwardconfirmations.Store})
				})
				route.Resource("conversations", routing.Resource{Show: conversations.Show, Update: conversations.Update})
				route.Prefix("/conversations/{conversation}").Name("conversations.").Group(func(route *routing.Router) {
					route.Resource("replies", routing.Resource{Store: conversationreplies.Store})
					route.Resource("notes", routing.Resource{Store: conversationnotes.Store})
					route.Singleton("attachment", routing.Singleton{Show: conversationattachments.Show})
				})
				route.Resource("saved-replies", routing.Resource{
					Index:   savedreplies.Index,
					Store:   savedreplies.Store,
					Update:  savedreplies.Update,
					Destroy: savedreplies.Destroy,
				})
			})

			route.Middleware(access.Marketing{}).Group(func(route *routing.Router) {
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
			})
		})

		route.Prefix("/admin").Name("admin.").Middleware(access.PlatformStaff{}).Group(func(route *routing.Router) {
			route.Get("/", overview.Show).Name("overview")
			route.Singleton("ingest", routing.Singleton{Show: ingest.Show})
			route.Redirect("/settings", "/admin/ingest")
			route.Redirect("/platform-connection", "/admin/ingest")
			route.Resource("dead-letter-replays", routing.Resource{Store: deadletterreplays.Store})
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
