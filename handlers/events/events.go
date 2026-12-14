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
	models.EventFilter
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Recipient, rule.Max(254)),
		rule.Field(&f.Source, rule.In("", "api", "campaign", "inbox", "direct")),
	)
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
	counts, err := models.EventTypeCountsOf(r, &workspace, filters.EventFilter)
	if err != nil {
		return web.Fail(err)
	}
	keys, err := model.Related[models.ApiKey](&workspace, "api_keys").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("events/Index", inertia.Props{
		"events": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := model.Related[models.EmailEvent](&workspace, "email_events").
				Scope(filters.Apply).
				With("message.api_key").
				Latest("occurred_at").
				Latest("id").
				CursorPaginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(filters.query()), nil
		}),
		"counts": counts,
		"keys":   keys,
	})
}

// query keeps the filters on the next page's link.
func (f *Filters) query() url.Values {
	values := url.Values{"event_type": {string(f.EventType)}, "recipient": {f.Recipient}, "source": {f.Source}}
	if f.ApiKeyID != nil {
		values.Set("api_key", f.ApiKeyID.String())
	}

	return values
}
