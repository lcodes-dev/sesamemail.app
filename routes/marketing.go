package routes

import (
	"go.laravel.com/routing"

	"app/access"
	"app/handlers/campaigns"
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
		route.Resource("contacts", routing.Resource{Store: contactlists.Contacts{}.Store, Destroy: contactlists.Contacts{}.Destroy})
		route.Resource("segments", routing.Resource{
			Store:   contactlists.Segments{}.Store,
			Update:  contactlists.Segments{}.Update,
			Destroy: contactlists.Segments{}.Destroy,
		})
		route.Resource("segment-previews", routing.Resource{Store: contactlists.SegmentPreviews{}.Store})
		route.Singleton("signup-form", routing.Singleton{Update: contactlists.SignupForm{}.Update})
		route.Middleware(access.BlogNewsletters{}).Group(func(route *routing.Router) {
			route.Singleton("feed", routing.Singleton{Store: contactlists.Feed{}.Store, Update: contactlists.Feed{}.Update, Destroy: contactlists.Feed{}.Destroy})
			route.Resource("feed-drafts", routing.Resource{Store: contactlists.FeedDrafts{}.Store})
		})
		route.Singleton("archive", routing.Singleton{Update: contactlists.Archive{}.Update})
		route.Resource("contact-imports", routing.Resource{Store: contactlists.Imports{}.Store})
	})
	route.Resource("contacts", routing.Resource{Show: contactlists.People{}.Show})
	route.Resource("campaign-estimates", routing.Resource{Store: campaigns.Estimates{}.Store})
	route.Resource("campaigns", routing.Resource{
		Index:   campaigns.Index,
		Show:    campaigns.Show,
		Store:   campaigns.Store,
		Update:  campaigns.Update,
		Destroy: campaigns.Destroy,
	})
	route.Prefix("/campaigns/{campaign}").Name("campaigns.").Group(func(route *routing.Router) {
		route.Resource("link-checks", routing.Resource{Store: campaigns.LinkChecks{}.Store})
		route.Singleton("pace", routing.Singleton{Update: campaigns.Pace{}.Update})
		route.Resource("placements", routing.Resource{Store: campaigns.Placements{}.Store, Update: campaigns.Placements{}.Update})
		route.Resource("provider-resumes", routing.Resource{Store: campaigns.ProviderResumes{}.Store})
		route.Singleton("publication", routing.Singleton{Store: campaigns.Publication{}.Store, Destroy: campaigns.Publication{}.Destroy})
		route.Resource("winners", routing.Resource{Store: campaigns.Winners{}.Store})
		route.Resource("launches", routing.Resource{Store: campaigns.Launches{}.Store})
		route.Singleton("pause", routing.Singleton{Store: campaigns.Pause{}.Store, Destroy: campaigns.Pause{}.Destroy})
		route.Resource("cancellations", routing.Resource{Store: campaigns.Cancellations{}.Store})
		route.Resource("retries", routing.Resource{Store: campaigns.Retries{}.Store})
		route.Resource("discards", routing.Resource{Store: campaigns.Discards{}.Store})
		route.Singleton("draft", routing.Singleton{Update: campaigns.Drafts{}.Update})
		route.Resource("duplicates", routing.Resource{Store: campaigns.Duplicates{}.Store})
		route.Resource("test-sends", routing.Resource{Store: campaigns.TestSends{}.Store})
	})
}
