package routes

import (
	"go.laravel.com/routing"

	"app/handlers/awsconnections"
	"app/handlers/awsconnections/productionaccessrequests"
	"app/handlers/awsconnections/regions"
	"app/handlers/awsconnections/stacks"
	"app/handlers/awsconnections/verifications"
	"app/handlers/billing/checkouts"
	"app/handlers/billing/portals"
	"app/handlers/billing/subscription"
	"app/handlers/settings"
	"app/handlers/settings/aws"
	"app/handlers/workspaces/memberships"
)

func settingsRoutes(route *routing.Router) {
	route.Resource("aws-connections", routing.Resource{
		Create: awsconnections.Create,
		Store:  awsconnections.Store,
		Show:   awsconnections.Show,
	})
	route.Post("/aws-connections/stacks", stacks.Store).Name("aws-connections.stacks.store")
	route.Delete("/aws-connections/stacks", stacks.Destroy).Name("aws-connections.stacks.destroy")
	route.Prefix("/aws-connections/{aws_connection}").Name("aws-connections.").Resource("verifications", routing.Resource{
		Store: verifications.Store,
	})
	route.Resource("connection-regions", routing.Resource{Store: regions.Store})
	route.Resource("production-access-requests", routing.Resource{Store: productionaccessrequests.Store})
	route.Redirect("/regions", "/w/{workspace}/settings")

	route.Singleton("settings", routing.Singleton{Show: settings.Show})
	route.Get("/settings/aws", aws.Show).Name("settings.aws")
	route.Resource("memberships", routing.Resource{
		Store:   memberships.Store,
		Update:  memberships.Update,
		Destroy: memberships.Destroy,
	})
	route.Resource("checkouts", routing.Resource{Store: checkouts.Store})
	route.Resource("billing-portals", routing.Resource{Store: portals.Store})
	route.Singleton("subscription", routing.Singleton{Update: subscription.Update})
}
