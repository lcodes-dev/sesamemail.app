package jobs

import "app/webhooks"

var All = []any{
	SendMessage{},
	webhooks.DeliverWebhook{},
}
