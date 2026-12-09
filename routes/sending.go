package routes

import (
	"go.laravel.com/routing"

	"app/handlers/developers"
	"app/handlers/events"
	"app/handlers/identities"
	"app/handlers/suppressions"
	"app/handlers/webhooks"
)

func sendingRoutes(route *routing.Router) {
	route.Get("/identity-imports", identities.Imports{}.Index).Name("identity-imports.index")
	route.Resource("identities", routing.Resource{
		Index:   identities.Index,
		Show:    identities.Show,
		Store:   identities.Store,
		Destroy: identities.Destroy,
	})
	route.Prefix("/identities/{identity}").Name("identities.").Group(func(route *routing.Router) {
		route.Resource("dns-checks", routing.Resource{Store: identities.DNSChecks{}.Store})
		route.Singleton("receiving", routing.Singleton{Store: identities.Receiving{}.Store})
		route.Resource("resends", routing.Resource{Store: identities.Resends{}.Store})
		route.Resource("senders", routing.Resource{Store: identities.Senders{}.Store, Destroy: identities.Senders{}.Destroy})
		route.Resource("test-sends", routing.Resource{Store: identities.TestSends{}.Store})
	})

	route.Singleton("developers", routing.Singleton{Show: developers.Show})
	route.Redirect("/direct-sending", "/w/{workspace}/developers")
	route.Resource("api-keys", routing.Resource{
		Index:   developers.APIKeys{}.Index,
		Store:   developers.APIKeys{}.Store,
		Destroy: developers.APIKeys{}.Destroy,
	})
	route.Resource("access-tokens", routing.Resource{
		Index:   developers.AccessTokens{}.Index,
		Store:   developers.AccessTokens{}.Store,
		Destroy: developers.AccessTokens{}.Destroy,
	})
	route.Redirect("/ai-connections", "/w/{workspace}/developers")
	route.Resource("ai-connections", routing.Resource{Destroy: developers.AIConnections{}.Destroy})

	route.Resource("events", routing.Resource{Index: events.Index})
	route.Resource("webhooks", routing.Resource{
		Index:   webhooks.Index,
		Store:   webhooks.Store,
		Update:  webhooks.Update,
		Destroy: webhooks.Destroy,
	})
	route.Prefix("/webhooks/{webhook}").Name("webhooks.").Group(func(route *routing.Router) {
		route.Resource("tests", routing.Resource{Store: webhooks.Tests{}.Store})
		route.Resource("retries", routing.Resource{Store: webhooks.Retries{}.Store})
	})
	route.Resource("webhook-secret-rotations", routing.Resource{Store: webhooks.SecretRotations{}.Store})

	route.Resource("suppressions", routing.Resource{
		Index:   suppressions.Index,
		Store:   suppressions.Store,
		Destroy: suppressions.Destroy,
	})
}
