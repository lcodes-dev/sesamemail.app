package events

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	webevents "app/handlers/events"
	"app/models"
)

type Filters struct {
	Type      models.EventType `json:"type"`
	Recipient string           `json:"recipient" transform:"lowercase"`
	MessageID *uuid.UUID       `json:"message_id"`
	Since     *time.Time       `json:"since"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Recipient, rule.Max(254)))
}

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.ReadScope); err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	events, err := webevents.Matching(model.Query[models.EmailEvent]().WhereEq("workspace_id", key.WorkspaceID), filters.Type, filters.Recipient).
		When(filters.MessageID != nil, func(q *model.Builder[models.EmailEvent]) *model.Builder[models.EmailEvent] {
			return q.WhereEq("message_id", *filters.MessageID)
		}).
		When(filters.Since != nil, func(q *model.Builder[models.EmailEvent]) *model.Builder[models.EmailEvent] {
			return q.Where("occurred_at", ">=", *filters.Since)
		}).
		CursorPaginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(events.WithQueryString())
}
