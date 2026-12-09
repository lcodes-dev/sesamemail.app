package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin/deadletterreplays"
	"app/handlers/admin/ingest"
	"app/handlers/admin/overview"
	"app/handlers/auth/emailverifications"
	"app/handlers/auth/invitations"
	"app/handlers/auth/passwordresets"
	"app/handlers/auth/registrations"
	"app/handlers/auth/sessions"
	"app/handlers/auth/setup"
	"app/handlers/auth/signedpasswordresets"
	"app/handlers/dashboard"
	"app/handlers/developers/apidocs"
	"app/handlers/home"
	"app/handlers/oauth/authorizations"
	"app/handlers/public/confirmations"
	"app/handlers/public/preferences"
	"app/handlers/public/unsubscribes"
	"app/handlers/workspaces"
	"app/handlers/workspaces/sendingpauses"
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

			settingsRoutes(route)
			sendingRoutes(route)
			templateRoutes(route)
			route.Middleware(access.Mailboxes{}).Group(mailboxRoutes)
			route.Middleware(access.Marketing{}).Group(marketingRoutes)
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
