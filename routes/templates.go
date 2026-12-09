package routes

import (
	"go.laravel.com/routing"

	"app/handlers/templateapprovals"
	"app/handlers/templateassets"
	"app/handlers/templatepreviewshares"
	"app/handlers/templates"
	"app/handlers/templatetestsends"
)

func templateRoutes(route *routing.Router) {
	route.Resource("templates", routing.Resource{
		Index:   templates.Index,
		Show:    templates.Show,
		Store:   templates.Store,
		Update:  templates.Update,
		Destroy: templates.Destroy,
	})
	route.Prefix("/templates/{template}").Name("templates.").Group(func(route *routing.Router) {
		route.Resource("approvals", routing.Resource{Store: templateapprovals.Store})
		route.Resource("test-sends", routing.Resource{Store: templatetestsends.Store})
		route.Resource("preview-shares", routing.Resource{Store: templatepreviewshares.Store})
	})
	route.Resource("template-assets", routing.Resource{
		Store:   templateassets.Store,
		Destroy: templateassets.Destroy,
	})
}
