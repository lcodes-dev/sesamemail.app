package jobs

import "app/internal/webhooks"

var All = []any{
	SendMessage{},
	webhooks.DeliverWebhook{},
}
