package subscriptions

import (
	"io"
	"net/http"

	"go.laravel.com/web"

	"app/billing"
)

// CreemWebhooks receives Creem's subscription events. Creem retries until it gets a 2xx, so a tampered event
// answers 401 and a handled one 200.
type CreemWebhooks struct{}

func (CreemWebhooks) Store(r *web.Request) *web.Response {
	if !billing.Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}
	if !billing.Verify(r, body, r.Header.Get("creem-signature")) {
		return web.Abort(http.StatusUnauthorized)
	}

	if err := billing.Handle(r, body); err != nil {
		return web.Fail(err)
	}

	return web.Text("")
}
