package apidocs

import (
	"encoding/json"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/resources"
)

func Show(r *web.Request) *web.Response {
	return inertia.Render("ApiDocs", inertia.Props{"spec": json.RawMessage(resources.OpenAPI)})
}

func Spec(r *web.Request) *web.Response {
	return web.JSON(json.RawMessage(resources.OpenAPI))
}
