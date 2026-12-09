package routes

import (
	"go.laravel.com/routing"

	"app/handlers/templates"
	"app/handlers/templates/approvals"
	"app/handlers/templates/assets"
	"app/handlers/templates/previewshares"
	"app/handlers/templates/testsends"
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
		route.Resource("approvals", routing.Resource{Store: approvals.Store})
		route.Resource("test-sends", routing.Resource{Store: testsends.Store})
		route.Resource("preview-shares", routing.Resource{Store: previewshares.Store})
	})
	route.Resource("template-assets", routing.Resource{
		Store:   assets.Store,
		Destroy: assets.Destroy,
	})
}
