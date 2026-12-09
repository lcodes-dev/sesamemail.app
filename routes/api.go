package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/api/domains"
	"app/handlers/api/events"
	"app/handlers/api/lists"
	"app/handlers/api/lists/contacts"
	"app/handlers/api/messages"
	"app/handlers/api/sends"
	"app/handlers/api/suppressions"
	"app/handlers/developers/apidocs"
	"app/internal/access"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/openapi.json", apidocs.Spec)

	route.Name("api.").Middleware(auth.Via(access.APIKey), middleware.ThrottlePerMinute(600)).Group(func(route *routing.Router) {
		route.Post("/send", sends.Store)
		route.Resource("messages", routing.Resource{Index: messages.Index, Show: messages.Show})
		route.Resource("domains", routing.Resource{Index: domains.Index})
		route.Resource("events", routing.Resource{Index: events.Index})
		route.Resource("suppressions", routing.Resource{
			Index:     suppressions.Index,
			Store:     suppressions.Store,
			Destroy:   suppressions.Destroy,
			Parameter: "email",
		})
		route.Middleware(access.MarketingAPI{}).Group(func(route *routing.Router) {
			route.Resource("lists", routing.Resource{Index: lists.Index})
			route.Prefix("/lists/{contact_list}").Name("lists.").Resource("contacts", routing.Resource{
				Store:     contacts.Store,
				Destroy:   contacts.Destroy,
				Parameter: "email",
			})
		})
	})
}
