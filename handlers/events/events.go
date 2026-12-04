package events

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Filters struct {
	EventType models.EventType `json:"event_type"`
	Recipient string           `json:"recipient" transform:"lowercase"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Recipient, rule.Max(254)))
}

type count struct {
	EventType string `json:"event_type"`
	Count     int64  `json:"count"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	counts, err := db.Select[count](r, `
		select event_type, count(*) as count from email_events
		where workspace_id = ? and (?::text = '' or recipient = ?)
		group by event_type order by count desc`,
		workspace.ID, filters.Recipient, filters.Recipient)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("events/Index", inertia.Props{
		"events": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := Matching(model.Related[models.EmailEvent](&workspace, "email_events"), filters.EventType, filters.Recipient).
				CursorPaginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(url.Values{"event_type": {string(filters.EventType)}, "recipient": {filters.Recipient}}), nil
		}),
		"counts": counts,
	})
}

// Matching narrows events to a type and a recipient, when they're given, newest first.
func Matching(q *model.Builder[models.EmailEvent], eventType models.EventType, recipient string) *model.Builder[models.EmailEvent] {
	return q.
		When(eventType != "", func(q *model.Builder[models.EmailEvent]) *model.Builder[models.EmailEvent] {
			return q.WhereEq("event_type", eventType)
		}).
		When(recipient != "", func(q *model.Builder[models.EmailEvent]) *model.Builder[models.EmailEvent] {
			return q.WhereEq("recipient", strings.ToLower(recipient))
		}).
		Latest("occurred_at").
		Latest("id")
}
