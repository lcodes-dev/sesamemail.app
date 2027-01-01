package routes

import (
	"net/http"

	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/handlers/api/relays"
)

// mailgunRoutes are the parts of Mailgun's API that apps send with. They sit at the root because Ghost keeps only the
// host of the address it's given.
func mailgunRoutes(route *routing.Router) {
	route.Middleware(access.MailgunKey{}, access.RecordAPIUsage{}, middleware.ThrottlePerMinute(600)).Group(func(route *routing.Router) {
		route.Prefix("/v3/{domain}").Middleware(relays.Domain{}).Group(func(route *routing.Router) {
			route.Post("/messages", relays.Messages{}.Store).Limits(relays.Limits).Middleware(relays.Form{})
			route.Get("/events", relays.Events{}.Index)
			route.Get("/events/{page}", relays.Events{}.Index)
			route.Delete("/{list}/{email}", relays.Suppressions{}.Destroy)
		})
		route.Any("/v3/{path...}", func(*web.Request) *web.Response {
			return web.Fail(&actions.SendError{
				Status:  http.StatusNotFound,
				Message: "Sesame doesn't have this part of Mailgun's API. See /docs/api#mailgun for what works.",
			})
		})
	})
}
