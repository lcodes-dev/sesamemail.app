package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/access"
	"app/handlers/api/sends"
	"app/handlers/developers"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/openapi.json", developers.APIDocs{}.Spec)

	route.Name("api.").Middleware(auth.Via(access.APIKey), middleware.ThrottlePerMinute(600)).Group(func(route *routing.Router) {
		route.Post("/send", sends.Store)
	})
}
