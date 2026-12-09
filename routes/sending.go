package routes

import (
	"go.laravel.com/routing"

	"app/handlers/developers"
	"app/handlers/developers/accesstokens"
	"app/handlers/developers/aiconnections"
	"app/handlers/developers/apikeys"
	"app/handlers/events"
	"app/handlers/identities"
	"app/handlers/identities/dnschecks"
	"app/handlers/identities/imports"
	"app/handlers/identities/receivings"
	"app/handlers/identities/resends"
	"app/handlers/identities/senders"
	"app/handlers/identities/testsends"
	"app/handlers/suppressions"
	"app/handlers/webhooks"
	"app/handlers/webhooks/retries"
	"app/handlers/webhooks/secretrotations"
	"app/handlers/webhooks/tests"
)

func sendingRoutes(route *routing.Router) {
	route.Get("/identity-imports", imports.Index).Name("identity-imports.index")
	route.Resource("identities", routing.Resource{
		Index:   identities.Index,
		Show:    identities.Show,
		Store:   identities.Store,
		Destroy: identities.Destroy,
	})
	route.Prefix("/identities/{identity}").Name("identities.").Group(func(route *routing.Router) {
		route.Resource("dns-checks", routing.Resource{Store: dnschecks.Store})
		route.Singleton("receiving", routing.Singleton{Store: receivings.Store})
		route.Resource("resends", routing.Resource{Store: resends.Store})
		route.Resource("senders", routing.Resource{Store: senders.Store, Destroy: senders.Destroy})
		route.Resource("test-sends", routing.Resource{Store: testsends.Store})
	})

	route.Singleton("developers", routing.Singleton{Show: developers.Show})
	route.Redirect("/direct-sending", "/w/{workspace}/developers")
	route.Resource("api-keys", routing.Resource{
		Index:   apikeys.Index,
		Store:   apikeys.Store,
		Destroy: apikeys.Destroy,
	})
	route.Resource("access-tokens", routing.Resource{
		Index:   accesstokens.Index,
		Store:   accesstokens.Store,
		Destroy: accesstokens.Destroy,
	})
	route.Redirect("/ai-connections", "/w/{workspace}/developers")
	route.Resource("ai-connections", routing.Resource{Destroy: aiconnections.Destroy})

	route.Resource("events", routing.Resource{Index: events.Index})
	route.Resource("webhooks", routing.Resource{
		Index:   webhooks.Index,
		Store:   webhooks.Store,
		Update:  webhooks.Update,
		Destroy: webhooks.Destroy,
	})
	route.Prefix("/webhooks/{webhook}").Name("webhooks.").Group(func(route *routing.Router) {
		route.Resource("tests", routing.Resource{Store: tests.Store})
		route.Resource("retries", routing.Resource{Store: retries.Store})
	})
	route.Resource("webhook-secret-rotations", routing.Resource{Store: secretrotations.Store})

	route.Resource("suppressions", routing.Resource{
		Index:   suppressions.Index,
		Store:   suppressions.Store,
		Destroy: suppressions.Destroy,
	})
}
