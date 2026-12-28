package campaigns

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
)

// Publication puts a campaign in its list's public archive.
type Publication struct{}

func (Publication) Store(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &campaign, db.Values{"published_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "It’s in the archive.")

	return web.Back()
}

func (Publication) Destroy(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &campaign, db.Values{"published_at": nil}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "It’s out of the archive.")

	return web.Back()
}
