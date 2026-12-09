package routes

import (
	"go.laravel.com/routing"

	"app/handlers/campaigns"
	"app/handlers/campaigns/cancellations"
	"app/handlers/campaigns/discards"
	"app/handlers/campaigns/launches"
	"app/handlers/campaigns/pauses"
	"app/handlers/campaigns/retries"
	"app/handlers/contactlists"
	"app/handlers/contactlists/contacts"
	"app/handlers/contactlists/imports"
)

func marketingRoutes(route *routing.Router) {
	route.Resource("contact-lists", routing.Resource{
		Index:   contactlists.Index,
		Show:    contactlists.Show,
		Store:   contactlists.Store,
		Update:  contactlists.Update,
		Destroy: contactlists.Destroy,
	})
	route.Prefix("/contact-lists/{contact_list}").Name("contact-lists.").Group(func(route *routing.Router) {
		route.Resource("contacts", routing.Resource{Store: contacts.Store, Destroy: contacts.Destroy})
		route.Resource("contact-imports", routing.Resource{Store: imports.Store})
	})
	route.Resource("campaigns", routing.Resource{
		Index:   campaigns.Index,
		Show:    campaigns.Show,
		Store:   campaigns.Store,
		Update:  campaigns.Update,
		Destroy: campaigns.Destroy,
	})
	route.Prefix("/campaigns/{campaign}").Name("campaigns.").Group(func(route *routing.Router) {
		route.Resource("launches", routing.Resource{Store: launches.Store})
		route.Singleton("pause", routing.Singleton{Store: pauses.Store, Destroy: pauses.Destroy})
		route.Resource("cancellations", routing.Resource{Store: cancellations.Store})
		route.Resource("retries", routing.Resource{Store: retries.Store})
		route.Resource("discards", routing.Resource{Store: discards.Store})
	})
}
