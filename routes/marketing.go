package routes

import (
	"go.laravel.com/routing"

	"app/handlers/campaigncancellations"
	"app/handlers/campaigndiscards"
	"app/handlers/campaignlaunches"
	"app/handlers/campaignpauses"
	"app/handlers/campaignretries"
	"app/handlers/campaigns"
	"app/handlers/contactlistcontacts"
	"app/handlers/contactlistimports"
	"app/handlers/contactlists"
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
		route.Resource("contacts", routing.Resource{Store: contactlistcontacts.Store, Destroy: contactlistcontacts.Destroy})
		route.Resource("contact-imports", routing.Resource{Store: contactlistimports.Store})
	})
	route.Resource("campaigns", routing.Resource{
		Index:   campaigns.Index,
		Show:    campaigns.Show,
		Store:   campaigns.Store,
		Update:  campaigns.Update,
		Destroy: campaigns.Destroy,
	})
	route.Prefix("/campaigns/{campaign}").Name("campaigns.").Group(func(route *routing.Router) {
		route.Resource("launches", routing.Resource{Store: campaignlaunches.Store})
		route.Singleton("pause", routing.Singleton{Store: campaignpauses.Store, Destroy: campaignpauses.Destroy})
		route.Resource("cancellations", routing.Resource{Store: campaigncancellations.Store})
		route.Resource("retries", routing.Resource{Store: campaignretries.Store})
		route.Resource("discards", routing.Resource{Store: campaigndiscards.Store})
	})
}
