package events

import (
	"context"
	"net/url"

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

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	counts, err := models.EventTypeCountsOf(r, workspace.ID, filters.Recipient)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("events/Index", inertia.Props{
		"events": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := model.Related[models.EmailEvent](&workspace, "email_events").Scope(models.EventsMatching(filters.EventType, filters.Recipient)).
				CursorPaginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(url.Values{"event_type": {string(filters.EventType)}, "recipient": {filters.Recipient}}), nil
		}),
		"counts": counts,
	})
}
