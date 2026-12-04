package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/access"
	"app/handlers/api/domains"
	"app/handlers/api/events"
	"app/handlers/api/lists"
	listcontacts "app/handlers/api/lists/contacts"
	"app/handlers/api/messages"
	"app/handlers/api/sends"
	"app/handlers/api/suppressions"
	"app/handlers/apidocs"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/openapi.json", apidocs.Spec)

	route.Middleware(auth.Via(access.APIKey), middleware.ThrottlePerMinute(600)).Group(func(route *routing.Router) {
		route.Post("/send", sends.Store)
		route.Get("/messages", messages.Index)
		route.Get("/messages/{message}", messages.Show)
		route.Get("/domains", domains.Index)
		route.Get("/events", events.Index)
		route.Get("/suppressions", suppressions.Index)
		route.Post("/suppressions", suppressions.Store)
		route.Delete("/suppressions/{email}", suppressions.Destroy)
		route.Get("/lists", lists.Index)
		route.Post("/lists/{contact_list}/contacts", listcontacts.Store)
		route.Delete("/lists/{contact_list}/contacts/{email}", listcontacts.Destroy)
	})
}
