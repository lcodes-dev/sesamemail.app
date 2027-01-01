package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/api/contacts"
	"app/handlers/api/enrollments"
	"app/handlers/api/events"
	"app/handlers/api/lists"
	"app/handlers/api/messages"
	"app/handlers/api/sends"
	"app/handlers/api/stats"
	"app/handlers/api/webhooks"
	"app/handlers/developers"
	"app/models"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/openapi.json", developers.APIDocs{}.Spec)

	route.Name("api.").Middleware(auth.Via(access.APIKey), access.RecordAPIUsage{}, middleware.ThrottlePerMinute(600), access.KeyWorkspace{}).Group(func(route *routing.Router) {
		route.Middleware(access.Scope(models.ScopeSend)).Group(func(route *routing.Router) {
			// A send can be up to 10 MB with its attachments, and JSON adds a little around them.
			route.Post("/send", sends.Store).Limits(web.Limits{Body: 12 << 20})
			route.Post("/send/batch", sends.Batches{}.Store).Limits(web.Limits{Body: 12 << 20})
			route.Resource("messages", routing.Resource{Show: messages.Show, Destroy: messages.Destroy})
		})

		route.Middleware(access.Scope(models.ScopeStats)).Get("/stats", stats.Index)

		route.Middleware(access.Scope(models.ScopeWebhooks)).Resource("webhooks", routing.Resource{
			Index:   webhooks.Index,
			Store:   webhooks.Store,
			Show:    webhooks.Show,
			Update:  webhooks.Update,
			Destroy: webhooks.Destroy,
		})

		route.Middleware(access.Scope(models.ScopeEvents), access.MarketingAPI{}).Group(func(route *routing.Router) {
			route.Post("/events", events.Store)
			route.Post("/events/batch", events.Batches{}.Store)
			route.Resource("automations/{automation}/enrollments", routing.Resource{
				Store: enrollments.Store, Destroy: enrollments.Destroy, Parameter: "email",
			})
		})

		route.Middleware(access.Scope(models.ScopeMarket), access.MarketingAPI{}).Group(func(route *routing.Router) {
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
