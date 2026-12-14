// Package workspaces lets people on the SaaS open workspaces of their own.
package workspaces

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

type NewWorkspace struct {
	Name       string `json:"name"`
	HomeRegion string `json:"home_region"`
}

func (f *NewWorkspace) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.HomeRegion, rule.Required, rule.In(services.From(r).Sesame.OfferedRegions()...)),
	), nil
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("workspaces/Create", inertia.Props{"regions": services.From(r).Sesame.OfferedRegions()})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewWorkspace]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.OpenWorkspace(r, user, form.Name, form.HomeRegion)
	if err != nil {
		return web.Fail(err)
	}
	audit := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      "workspace.created",
		WorkspaceID: &workspace.ID,
		TargetType:  "workspace",
		TargetID:    workspace.ID.String(),
		IP:          r.IP(),
	}
	if _, err := audit.Record(r); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("aws-connections.create", "workspace", &workspace)
}
