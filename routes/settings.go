package routes

import (
	"go.laravel.com/routing"

	"app/handlers/awsconnections"
	"app/handlers/settings"
	"app/handlers/subscriptions"
	"app/handlers/workspaces"
)

func settingsRoutes(route *routing.Router) {
	route.Resource("aws-connections", routing.Resource{
		Create: awsconnections.Create,
		Store:  awsconnections.Store,
		Show:   awsconnections.Show,
	})
	route.Post("/aws-connections/stacks", awsconnections.Stacks{}.Store).Name("aws-connections.stacks.store")
	route.Delete("/aws-connections/stacks", awsconnections.Stacks{}.Destroy).Name("aws-connections.stacks.destroy")
	route.Prefix("/aws-connections/{aws_connection}").Name("aws-connections.").Resource("verifications", routing.Resource{
		Store: awsconnections.Verifications{}.Store,
	})
	route.Resource("connection-regions", routing.Resource{Store: awsconnections.Regions{}.Store})
	route.Resource("production-access-requests", routing.Resource{Store: awsconnections.ProductionAccessRequests{}.Store})
	route.Resource("dead-letter-replays", routing.Resource{Store: awsconnections.DeadLetterReplays{}.Store})
	route.Redirect("/regions", "/w/{workspace}/settings")

	route.Singleton("settings", routing.Singleton{Show: settings.Show})
	route.Get("/settings/aws", settings.AWS{}.Show).Name("settings.aws")
	route.Resource("memberships", routing.Resource{
		Store:   workspaces.Memberships{}.Store,
		Update:  workspaces.Memberships{}.Update,
		Destroy: workspaces.Memberships{}.Destroy,
	})
	route.Resource("checkouts", routing.Resource{Store: subscriptions.Checkouts{}.Store})
	route.Resource("billing-portals", routing.Resource{Store: subscriptions.Portals{}.Store})
	route.Singleton("subscription", routing.Singleton{Update: subscriptions.Plan{}.Update})
	route.Singleton("unfinished-checkout", routing.Singleton{Destroy: subscriptions.UnfinishedCheckout{}.Destroy})
}
