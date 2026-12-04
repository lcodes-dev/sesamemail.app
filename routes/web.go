package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/admin/overview"
	"app/handlers/dashboard"
	"app/handlers/home"
	"app/handlers/invitations"
	"app/handlers/passwordresets"
	"app/handlers/sessions"
	"app/handlers/setup"
	"app/handlers/signedpasswordresets"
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
	})

	route.Get("/invitations/{token}", invitations.Show).Name("invitations.show")
	route.Post("/invitations/{token}", invitations.Store)

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/", home.Show).Name("home")
		route.Delete("/logout", sessions.Destroy)

		route.Prefix("/w/{workspace}").Middleware(web.MiddlewareFunc(access.Member)).Group(func(route *routing.Router) {
			route.Get("/", dashboard.Show).Name("dashboard.show")
		})

		route.Prefix("/admin").Name("admin.").Middleware(web.MiddlewareFunc(access.PlatformStaff)).Group(func(route *routing.Router) {
			route.Get("/", overview.Show).Name("overview")
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
