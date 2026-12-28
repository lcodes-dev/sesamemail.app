package contactlists

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/models"
)

// People are the workspace's contacts, whatever lists they're on.
type People struct{}

type TimelineFilters struct {
	Before *time.Time `json:"before"`
}

func (People) Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	contact, err := model.Query[models.Contact]().With("lists").WhereEq("workspace_id", workspace.ID).FromRoute(r, "contact")
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[TimelineFilters]()
	if err != nil {
		return web.Fail(err)
	}
	before := date.Now(r).Add(time.Second)
	if filters.Before != nil {
		before = *filters.Before
	}

	return inertia.Render("contacts/Show", inertia.Props{
		"contact": contact,
		"timeline": inertia.Lazy(func(ctx context.Context) ([]models.TimelineEntry, error) {
			return models.TimelineOf(ctx, &contact, before)
		}),
	})
}
