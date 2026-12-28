package deliverability

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/models"
	"app/postmaster"
	"app/services"
)

const postmasterState = "postmaster_state"

// Postmaster connects the Google account that has the workspace's domains in Google Postmaster Tools.
type Postmaster struct{}

func (Postmaster) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	if services.From(r).Sesame.GoogleClientID == "" {
		return web.Abort(http.StatusNotFound)
	}
	state := rand.Text()
	r.Session().Put(postmasterState, state+" "+workspace.Slug)
	url, err := postmaster.AuthURL(r, state)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(url)
}

func (Postmaster) Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	if err := postmaster.Disconnect(r, &workspace); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Google Postmaster was disconnected.")

	return web.Back()
}

// PostmasterCallback is where Google sends the person back, on one address for every workspace.
func PostmasterCallback(r *web.Request) *web.Response {
	started, _ := r.Session().Pull[string](postmasterState)
	state, slug, _ := strings.Cut(started, " ")
	if state == "" || state != r.URL.Query().Get("state") {
		return web.Redirect("/")
	}
	workspace, err := model.Query[models.Workspace]().WhereEq("slug", slug).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("deliverability.show", "workspace", &workspace)
	code := r.URL.Query().Get("code")
	if code == "" {
		return back
	}
	err = postmaster.Connect(r, &workspace, models.CurrentUser(r), code)
	if errors.Is(err, postmaster.ErrRevoked) {
		inertia.Flash(r, "toast", "Google didn't accept that. Try connecting again.")
		return back
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Google Postmaster is connected.")

	return back
}
