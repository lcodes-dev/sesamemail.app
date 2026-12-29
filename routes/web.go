package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/accounts"
	"app/handlers/admin/ingest"
	"app/handlers/admin/overview"
	"app/handlers/commandmenu"
	"app/handlers/dashboard"
	"app/handlers/deliverability"
	"app/handlers/developers"
	"app/handlers/oauth/authorizations"
	"app/handlers/public"
	"app/handlers/site"
	"app/handlers/workspaces"
)

func Web(route *routing.Router, cfg *config.Config) {
	noindex := head.Head{Robots: "noindex, nofollow"}

	route.Middleware(access.SetupPending{}).WithHead(noindex).Group(func(route *routing.Router) {
		route.Get("/setup", accounts.Setup{}.Create).Name("setup")
		route.Post("/setup", accounts.Setup{}.Store)
	})

	route.Middleware(access.Guest{}).Group(func(route *routing.Router) {
		route.Get("/login", accounts.Sessions{}.Create).Name("login").WithHead(head.Head{
			Title:         "Log in · Sesame Mail",
			TitleTemplate: "%s",
			Description:   "Log in to your Sesame Mail account.",
			Canonical:     head.CurrentURL(),
			Robots:        "noindex, follow",
		})
		route.Post("/login", accounts.Sessions{}.Store)
		route.Get("/forgot-password", accounts.PasswordResets{}.Create).WithHead(noindex)
		route.Post("/forgot-password", accounts.PasswordResets{}.Store).
			Middleware(middleware.Throttle{Limit: rate.PerHour(5), Bucket: "password-resets"})
		route.Get("/reset-password/{token}", accounts.PasswordResets{}.Edit).Name("password.reset").WithHead(noindex)
		route.Post("/reset-password", accounts.PasswordResets{}.Update).
			Middleware(middleware.Throttle{Limit: rate.PerHour(10), Bucket: "password-reset-submit"})

		route.Middleware(access.Saas{}).Group(func(route *routing.Router) {
			route.Get("/register", accounts.Registrations{}.Create).Name("register").WithHead(head.Head{
				Title:         "Create your account · Sesame Mail",
				TitleTemplate: "%s",
				Description:   "Start your 7-day free trial of Sesame Mail on your own Amazon SES account.",
				Canonical:     head.CurrentURL(),
				Type:          "website",
				SiteName:      "Sesame Mail",
				Images:        []head.Image{site.OGImage},
				TwitterCard:   "summary_large_image",
				Robots:        "noindex, follow",
			})
			route.Post("/register", accounts.Registrations{}.Store).
				Middleware(middleware.Throttle{Limit: rate.PerHour(10), And: []rate.Limit{rate.PerDay(20)}, Bucket: "registrations"})
		})
	})

	route.Middleware(middleware.ValidateSignature{}).WithHead(noindex).Group(func(route *routing.Router) {
		route.Get("/password-resets/{user}", accounts.SignedPasswordResets{}.Edit).Name("password-resets.edit")
		route.Post("/password-resets/{user}", accounts.SignedPasswordResets{}.Update)
		route.Get("/c/{contact}/{contact_list}", public.Confirmations{}.Show).Name("confirmations.show")
		route.Post("/c/{contact}/{contact_list}", public.Confirmations{}.Store)
		route.Get("/u/relayed/{workspace}", public.RelayedUnsubscribes{}.Show).Name("relayed-unsubscribes.show")
		route.Get("/u/{contact}/{contact_list}", public.Unsubscribes{}.Show).Name("unsubscribes.show")
		route.Get("/p/{contact}", public.Preferences{}.Show).Name("preferences.show")
		route.Put("/p/{contact}", public.Preferences{}.Update)
	})

	route.Get("/f/{signup_form}", public.SignupForms{}.Show).Name("signup-forms.show")
	route.Post("/f/{signup_form}/signups", public.Signups{}.Store).
		Middleware(middleware.Throttle{Limit: rate.PerMinute(5), And: []rate.Limit{rate.PerHour(30)}, Bucket: "signups"})
	route.Get("/a/{archive}", public.Archives{}.Index).Name("archives.show")

	route.Get("/docs/api", developers.APIDocs{}.Show)
	route.Get("/", site.Home).Name("home")
	route.Middleware(access.Saas{}).Group(siteRoutes)
	route.Get("/invitations/{token}", accounts.Invitations{}.Show).Name("invitations.show").WithHead(noindex)
	route.Post("/invitations/{token}", accounts.Invitations{}.Store)

	route.Middleware(auth.Authenticate{}).WithHead(noindex).Group(func(route *routing.Router) {
		route.Delete("/logout", accounts.Sessions{}.Destroy)
		route.Put("/account/email-preferences", accounts.EmailPreferences{}.Update)

		route.Get("/verify-email", accounts.EmailVerifications{}.Create).Name("verification.notice")
		route.Post("/verify-email", accounts.EmailVerifications{}.Store).
			Middleware(middleware.Throttle{Limit: rate.PerMinute(1), And: []rate.Limit{rate.PerDay(5)}, Bucket: "verification-resend"})
		route.Get("/verify-email/{id}/{hash}", accounts.EmailVerifications{}.Show).Name("verification.verify").
			Middleware(middleware.Throttle{Limit: rate.PerMinute(6), Bucket: "verification-verify"})

		route.Middleware(auth.RequireVerifiedEmail{}).Group(func(route *routing.Router) {
			route.Get("/overview", dashboard.Home{}.Show).Name("overview")
			route.Get("/oauth/authorize", authorizations.Create).Name("oauth.authorize")
			route.Post("/oauth/authorize", authorizations.Store)
			route.Get("/postmaster/callback", deliverability.PostmasterCallback).Name("postmaster.callback")

			route.Prefix("/w/{workspace}").Middleware(access.Member{}).Group(func(route *routing.Router) {
				route.Get("/overview", dashboard.Show).Name("dashboard.show")
				route.Singleton("sending-pause", routing.Singleton{Destroy: workspaces.SendingPause{}.Destroy})
				route.Singleton("command-menu", routing.Singleton{Show: commandmenu.Show})

				settingsRoutes(route)
				sendingRoutes(route)
				templateRoutes(route)
				route.Middleware(access.Mailboxes{}).Group(mailboxRoutes)
				route.Middleware(access.Marketing{}).Group(func(route *routing.Router) {
					marketingRoutes(route)
					automationRoutes(route)
				})
			})
		})

		route.Prefix("/admin").Name("admin.").Middleware(access.Saas{}, access.PlatformStaff{}).Group(func(route *routing.Router) {
			route.Get("/", overview.Show).Name("overview")
			route.Singleton("ingest", routing.Singleton{Show: ingest.Show})
			route.Redirect("/settings", "/admin/ingest")
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
