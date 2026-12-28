package routes

import (
	"go.laravel.com/routing"

	"app/handlers/automations"
)

func automationRoutes(route *routing.Router) {
	route.Resource("automations", routing.Resource{
		Index:   automations.Index,
		Create:  automations.Create,
		Show:    automations.Show,
		Store:   automations.Store,
		Update:  automations.Update,
		Destroy: automations.Destroy,
	})
	route.Prefix("/automations/{automation}").Name("automations.").Group(func(route *routing.Router) {
		route.Resource("versions", routing.Resource{Store: automations.Versions{}.Store})
		route.Singleton("pause", routing.Singleton{Store: automations.Pause{}.Store, Destroy: automations.Pause{}.Destroy})
		route.Resource("enrollments", routing.Resource{Destroy: automations.Enrollments{}.Destroy})
	})
}
