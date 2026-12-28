// Package listeners lists what reacts to the app's events.
package listeners

import (
	laravel "go.laravel.com"

	"app/webhooks"
)

var All = []laravel.Listener{
	laravel.Listen(webhooks.Queue),
}
