package developers

import (
	"encoding/json"

	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/site"
	"app/resources"
)

type APIDocs struct{}

func (APIDocs) Show(r *web.Request) *web.Response {
	const (
		title       = "API reference · Sesame Mail"
		description = "REST API reference for Sesame Mail: send transactional email, manage domains, templates, contacts, lists, and suppressions via OpenAPI."
	)
	root := site.AppRoot(r)
	pageURL := root + r.URL.EscapedPath()

	head.Merge(r, site.HeadFor(
		r,
		title,
		description,
		jsonld.WebPage{Name: title, Description: description, URL: pageURL},
		jsonld.Breadcrumbs{
			{Name: "Home", URL: root + "/"},
			{Name: "API reference", URL: pageURL},
		},
	))

	return inertia.Render("ApiDocs", inertia.Props{"spec": json.RawMessage(resources.OpenAPI)})
}

func (APIDocs) Spec(r *web.Request) *web.Response {
	return web.JSON(json.RawMessage(resources.OpenAPI))
}
