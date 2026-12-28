package routes

import (
	"go.laravel.com/routing"

	"app/handlers/templates"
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
		route.Resource("approvals", routing.Resource{Store: templates.Approvals{}.Store})
		route.Resource("test-sends", routing.Resource{Store: templates.TestSends{}.Store})
		route.Resource("markdown-previews", routing.Resource{Store: templates.MarkdownPreviews{}.Store})
		route.Resource("preview-shares", routing.Resource{Store: templates.PreviewShares{}.Store})
	})
	route.Singleton("template-layout", routing.Singleton{Update: templates.Layout{}.Update})
	route.Resource("template-assets", routing.Resource{
		Store:   templates.Assets{}.Store,
		Destroy: templates.Assets{}.Destroy,
	})
}
