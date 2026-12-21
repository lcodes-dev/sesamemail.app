package routes

import (
	"go.laravel.com/routing"

	"app/handlers/developers"
	"app/handlers/events"
	"app/handlers/identities"
	"app/handlers/suppressions"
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
		route.Resource("dns-setups", routing.Resource{Store: identities.DNSSetups{}.Store})
		route.Singleton("receiving", routing.Singleton{Store: identities.Receiving{}.Store, Destroy: identities.Receiving{}.Destroy})
		route.Resource("resends", routing.Resource{Store: identities.Resends{}.Store})
		route.Resource("senders", routing.Resource{Store: identities.Senders{}.Store, Destroy: identities.Senders{}.Destroy})
		route.Resource("test-sends", routing.Resource{Store: identities.TestSends{}.Store})
	})

	route.Singleton("developers", routing.Singleton{Show: developers.Show})
	route.Redirect("/direct-sending", "/w/{workspace}/developers")
	route.Redirect("/api-keys", "/w/{workspace}/developers")
	route.Resource("api-keys", routing.Resource{
		Store:   developers.APIKeys{}.Store,
		Destroy: developers.APIKeys{}.Destroy,
	})
	route.Redirect("/ai-connections", "/w/{workspace}/developers")
	route.Resource("ai-connections", routing.Resource{Destroy: developers.AIConnections{}.Destroy})

	route.Resource("events", routing.Resource{Index: events.Index})

	route.Resource("suppressions", routing.Resource{
		Index:   suppressions.Index,
		Store:   suppressions.Store,
		Destroy: suppressions.Destroy,
	})
}
