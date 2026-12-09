package routes

import (
	"go.laravel.com/routing"

	"app/handlers/accesstokens"
	"app/handlers/aiconnections"
	"app/handlers/apikeys"
	"app/handlers/developers"
	"app/handlers/events"
	"app/handlers/identities"
	"app/handlers/identitydnschecks"
	"app/handlers/identityimports"
	"app/handlers/identityreceivings"
	"app/handlers/identityresends"
	"app/handlers/identitysenders"
	"app/handlers/identitytestsends"
	"app/handlers/suppressions"
	"app/handlers/webhookretries"
	"app/handlers/webhooks"
	"app/handlers/webhooksecretrotations"
	"app/handlers/webhooktests"
)

func sendingRoutes(route *routing.Router) {
	route.Get("/identity-imports", identityimports.Index).Name("identity-imports.index")
	route.Resource("identities", routing.Resource{
		Index:   identities.Index,
		Show:    identities.Show,
		Store:   identities.Store,
		Destroy: identities.Destroy,
	})
	route.Prefix("/identities/{identity}").Name("identities.").Group(func(route *routing.Router) {
		route.Resource("dns-checks", routing.Resource{Store: identitydnschecks.Store})
		route.Singleton("receiving", routing.Singleton{Store: identityreceivings.Store})
		route.Resource("resends", routing.Resource{Store: identityresends.Store})
		route.Resource("senders", routing.Resource{Store: identitysenders.Store, Destroy: identitysenders.Destroy})
		route.Resource("test-sends", routing.Resource{Store: identitytestsends.Store})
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
		route.Resource("tests", routing.Resource{Store: webhooktests.Store})
		route.Resource("retries", routing.Resource{Store: webhookretries.Store})
	})
	route.Resource("webhook-secret-rotations", routing.Resource{Store: webhooksecretrotations.Store})

	route.Resource("suppressions", routing.Resource{
		Index:   suppressions.Index,
		Store:   suppressions.Store,
		Destroy: suppressions.Destroy,
	})
}
