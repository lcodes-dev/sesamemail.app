package audience

import (
	"context"
	"regexp"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"uuid"

	"app/events"
	"app/models"
)

// EventName is what the name of a tracked event looks like.
var EventName = regexp.MustCompile(`^[a-z0-9_.:-]{1,64}$`)

type Tracked struct {
	Member     NewMember
	Name       string
	Properties map[string]any
	OccurredAt *time.Time
}

// Track remembers something a contact did in the customer's product, and adds the contact if they're new. It puts them
// on no list.
func Track(ctx context.Context, workspaceID uuid.UUID, tracked Tracked) (models.ContactEvent, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.ContactEvent, error) {
		contact, _, err := Upsert(ctx, workspaceID, tracked.Member)
		if err != nil {
			return models.ContactEvent{}, err
		}
		if tracked.Properties == nil {
			tracked.Properties = map[string]any{}
		}
		now := date.Now(ctx)
		happened := models.ContactEvent{
			WorkspaceID: workspaceID, ContactID: contact.ID, Name: tracked.Name,
			Properties: db.NewJSON(tracked.Properties), OccurredAt: now, CreatedAt: now,
		}
		if tracked.OccurredAt != nil {
			happened.OccurredAt = *tracked.OccurredAt
		}
		if err := model.Create(ctx, &happened); err != nil {
			return happened, err
		}

		return happened, event.Dispatch(ctx, events.Activity{
			WorkspaceID: workspaceID, Type: events.ContactTracked, OccurredAt: happened.OccurredAt, ContactID: &contact.ID,
			Data: map[string]any{"name": happened.Name, "properties": tracked.Properties},
		})
	})
}
