package routes

import (
	"go.laravel.com/routing"

	"app/handlers/deliverability"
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
	route.Resource("send-credentials", routing.Resource{
		Store:   developers.SendCredentials{}.Store,
		Destroy: developers.SendCredentials{}.Destroy,
	})
	route.Redirect("/webhooks", "/w/{workspace}/developers")
	route.Resource("webhooks", routing.Resource{
		Store:   developers.Webhooks{}.Store,
		Show:    developers.Webhooks{}.Show,
		Update:  developers.Webhooks{}.Update,
		Destroy: developers.Webhooks{}.Destroy,
	})
	route.Prefix("/webhooks/{webhook}").Name("webhooks.").Group(func(route *routing.Router) {
		route.Resource("secrets", routing.Resource{Store: developers.WebhookSecrets{}.Store})
		route.Resource("deliveries", routing.Resource{Store: developers.WebhookDeliveries{}.Store})
	})
	route.Redirect("/ai-connections", "/w/{workspace}/developers")
	route.Resource("ai-connections", routing.Resource{Destroy: developers.AIConnections{}.Destroy})

	route.Resource("events", routing.Resource{Index: events.Index})

	route.Singleton("deliverability", routing.Singleton{Show: deliverability.Show})
	route.Prefix("/deliverability").Name("deliverability.").Group(func(route *routing.Router) {
		route.Put("/senders/{identity}/pace", deliverability.Pace{}.Update).Name("pace.update")
		route.Post("/senders/{identity}/recoveries", deliverability.Recoveries{}.Store).Name("recoveries.store")
		route.Delete("/senders/{identity}/recoveries/{recovery}", deliverability.Recoveries{}.Destroy).Name("recoveries.destroy")
		route.Post("/regions/{region}/dedicated-ips", deliverability.DedicatedIPs{}.Store).Name("dedicated-ips.store")
		route.Delete("/regions/{region}/dedicated-ips", deliverability.DedicatedIPs{}.Destroy).Name("dedicated-ips.destroy")
		route.Post("/regions/{region}/tracking-domain", deliverability.TrackingDomain{}.Store).Name("tracking-domain.store")
		route.Put("/regions/{region}/tracking-domain", deliverability.TrackingDomain{}.Update).Name("tracking-domain.update")
		route.Delete("/regions/{region}/tracking-domain", deliverability.TrackingDomain{}.Destroy).Name("tracking-domain.destroy")
		route.Put("/regions/{region}", deliverability.Switches{}.Update).Name("regions.update")
		route.Singleton("postmaster", routing.Singleton{Store: deliverability.Postmaster{}.Store, Destroy: deliverability.Postmaster{}.Destroy})
	})

	route.Post("/suppressions/sync", suppressions.Syncs{}.Store).Name("suppressions.sync")
	route.Post("/suppressions/imports", suppressions.Imports{}.Store)
	route.Resource("suppressions", routing.Resource{
		Index:   suppressions.Index,
		Store:   suppressions.Store,
		Destroy: suppressions.Destroy,
	})
}
