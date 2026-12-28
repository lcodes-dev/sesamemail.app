package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/api/contacts"
	"app/handlers/api/lists"
	"app/handlers/api/sends"
	"app/handlers/developers"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/openapi.json", developers.APIDocs{}.Spec)

	route.Name("api.").Middleware(auth.Via(access.APIKey), middleware.ThrottlePerMinute(600)).Group(func(route *routing.Router) {
		route.Post("/send", sends.Store).Limits(web.Limits{Body: 12 << 20})

		route.Middleware(access.MarketingAPI{}).Group(func(route *routing.Router) {
			route.Resource("lists", routing.Resource{
				Index:   lists.Index,
				Store:   lists.Store,
				Show:    lists.Show,
				Update:  lists.Update,
				Destroy: lists.Destroy,
			})
			route.Resource("contacts", routing.Resource{
				Index:     contacts.Index,
				Show:      contacts.Show,
				Update:    contacts.Update,
				Destroy:   contacts.Destroy,
				Parameter: "email",
			})
		})
	})
}
