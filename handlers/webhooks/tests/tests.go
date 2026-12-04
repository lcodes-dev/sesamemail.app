package tests

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/webhooks"
	sending "app/webhooks"
)

func Store(r *web.Request) *web.Response {
	workspace, endpoint, err := webhooks.Find(r)
	if err != nil {
		return web.Fail(err)
	}

	data := map[string]any{"message": "This is a test from Sesame."}
	if _, err := sending.Queue(r, &workspace, &endpoint, "test", nil, data); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Test sent to "+endpoint.URL+".")

	return webhooks.RedirectToIndex(&workspace)
}
