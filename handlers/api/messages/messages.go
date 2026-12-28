// Package messages shows what became of an email sent over the API, and cancels one that hasn't gone out.
package messages

import (
	"encoding/json"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
	"app/webhooks"
)

type message struct {
	ID        uuid.UUID           `json:"id"`
	State     models.MessageState `json:"state"`
	Reason    *string             `json:"reason"`
	From      string              `json:"from"`
	To        string              `json:"to"`
	ClientRef *string             `json:"client_ref"`
	Region    string              `json:"region"`
	SendAt    *time.Time          `json:"send_at"`
	CreatedAt time.Time           `json:"created_at"`
	// Events are what a webhook would have received about the email, oldest first.
	Events []json.RawMessage `json:"events"`
}

func Show(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	stored, err := model.Related[models.EmailEvent](&found, "email_events").OrderBy("occurred_at").Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	answer := message{
		ID: found.ID, State: found.State, Reason: found.StateReason, From: found.FromAddress, To: found.RecipientsPreview,
		ClientRef: found.ClientRef, Region: found.Region, SendAt: found.SendAfter, CreatedAt: found.CreatedAt, Events: []json.RawMessage{},
	}
	for i := range stored {
		activity, ok := stored[i].Activity(nil)
		if !ok {
			continue
		}
		event, err := webhooks.Payload(activity)
		if err != nil {
			return web.Fail(err)
		}
		answer.Events = append(answer.Events, event)
	}

	return web.JSON(answer)
}

func Destroy(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.CancelMessage(r, &found); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"id": found.ID, "state": found.State})
}

func find(r *web.Request) (models.Message, error) {
	workspace := access.Workspace(r)

	return model.Related[models.Message](&workspace, "messages").FromRoute(r, "message")
}
