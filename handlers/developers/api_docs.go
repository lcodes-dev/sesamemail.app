package developers

import (
	"encoding/json"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/resources"
)

type APIDocs struct{}

func (APIDocs) Show(r *web.Request) *web.Response {
	return inertia.Render("ApiDocs", inertia.Props{"spec": json.RawMessage(resources.OpenAPI)})
}

func (APIDocs) Spec(r *web.Request) *web.Response {
	return web.JSON(json.RawMessage(resources.OpenAPI))
}
