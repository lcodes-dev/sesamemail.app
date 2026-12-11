package conversations

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
)

// Retries sends a reply that failed again.
type Retries struct{}

type Retry struct {
	MessageID uuid.UUID `json:"message_id"`
}

func (Retries) Store(r *web.Request) *web.Response {
	workspace, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.WorkConversations(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form Retry
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	reply, err := model.Related[models.ConversationMessage](&conversation, "messages").
		WhereEq("kind", models.OutboundMessage).WhereEq("id", form.MessageID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	deliveries, err := models.DeliveriesOf(r, []models.ConversationMessage{reply})
	if err != nil {
		return web.Fail(err)
	}
	if deliveries[reply.ID].Status != models.ReplyFailed {
		return web.Invalid("message_id", "Only a reply that failed can be sent again.")
	}

	if err := actions.RetryReply(r, &conversation, &reply); err != nil {
		if refused, ok := errors.AsType[*actions.SendError](err); ok {
			return web.Invalid("message_id", "Not sent: "+refused.Message)
		}
		return web.Fail(err)
	}

	return web.Back()
}
