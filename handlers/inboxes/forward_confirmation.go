package inboxes

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

// ForwardConfirmation marks an inbox's forward as confirmed.
type ForwardConfirmation struct{}

// Store is the forward confirmed, or its provider not asking: either way the next step is a test.
func (ForwardConfirmation) Store(r *web.Request) *web.Response {
	return change(r, db.Values{"forward_confirmed_at": date.Now(r)})
}
