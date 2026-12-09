package routes

import (
	"go.laravel.com/routing"

	"app/handlers/awsconnectionregions"
	"app/handlers/awsconnections"
	"app/handlers/awsconnectionstacks"
	"app/handlers/awsconnectionverifications"
	"app/handlers/awssettings"
	"app/handlers/billingportals"
	"app/handlers/checkouts"
	"app/handlers/memberships"
	"app/handlers/productionaccessrequests"
	"app/handlers/settings"
	"app/handlers/subscription"
)

func settingsRoutes(route *routing.Router) {
	route.Resource("aws-connections", routing.Resource{
		Create: awsconnections.Create,
		Store:  awsconnections.Store,
		Show:   awsconnections.Show,
	})
	route.Post("/aws-connections/stacks", awsconnectionstacks.Store).Name("aws-connections.stacks.store")
	route.Delete("/aws-connections/stacks", awsconnectionstacks.Destroy).Name("aws-connections.stacks.destroy")
	route.Prefix("/aws-connections/{aws_connection}").Name("aws-connections.").Resource("verifications", routing.Resource{
		Store: awsconnectionverifications.Store,
	})
	route.Resource("connection-regions", routing.Resource{Store: awsconnectionregions.Store})
	route.Resource("production-access-requests", routing.Resource{Store: productionaccessrequests.Store})
	route.Redirect("/regions", "/w/{workspace}/settings")

	route.Singleton("settings", routing.Singleton{Show: settings.Show})
	route.Get("/settings/aws", awssettings.Show).Name("settings.aws")
	route.Resource("memberships", routing.Resource{
		Store:   memberships.Store,
		Update:  memberships.Update,
		Destroy: memberships.Destroy,
	})
	route.Resource("checkouts", routing.Resource{Store: checkouts.Store})
	route.Resource("billing-portals", routing.Resource{Store: billingportals.Store})
	route.Singleton("subscription", routing.Singleton{Update: subscription.Update})
}
