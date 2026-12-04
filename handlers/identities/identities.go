package identities

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type AddDomain struct {
	workspace *models.Workspace

	Name   string `json:"name" transform:"lowercase"`
	Region string `json:"region"`
}

func (f *AddDomain) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(253),
			rule.Regex(`(?i)\A(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?\z`)).Label("domain"),
		rule.Field(&f.Region, rule.Required, models.ActiveRegion(f.workspace)),
	)
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	identities, err := model.Related[models.Identity](&workspace, "identities").
		WithCount("senders").
		OrderByDesc("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions, err := model.Related[models.WorkspaceRegion](&workspace, "regions").
		WhereEq("status", models.WorkspaceRegionActive).
		OrderBy("region").
		Pluck[string](r, "region")
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("identities/Index", inertia.Props{
		"identities": identities,
		"regions":    regions,
		"can_manage": canManage,
	})
}

func Show(r *web.Request) *web.Response {
	workspace, identity, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}

	records, err := model.Related[models.DnsRecord](&identity, "dns_records").OrderBy("purpose").OrderBy("host").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := model.Related[models.Sender](&identity, "senders").OrderBy("local_part").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	region, err := model.Find[models.WorkspaceRegion](r, identity.WorkspaceRegionID)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("identities/Show", inertia.Props{
		"identity":          identity,
		"records":           records,
		"senders":           senders,
		"configuration_set": region.ConfigSet,
		"can_manage":        canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	form := AddDomain{workspace: &workspace}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	name := strings.TrimSuffix(form.Name, ".")
	identity, err := actions.AddIdentity(r, models.CurrentUser(r), &workspace, models.DomainIdentity, name, form.Region)
	if err != nil {
		return web.Fail(err)
	}

	return RedirectToShow(&workspace, &identity)
}

func Destroy(r *web.Request) *web.Response {
	workspace, identity, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &models.CurrentUser(r).ID,
		Action:      "identity.deleted",
		WorkspaceID: &workspace.ID,
		TargetType:  "identity",
		TargetID:    identity.ID.String(),
		Summary:     map[string]any{"name": identity.Name, "region": identity.Region},
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", identity.Name+" was deleted.")
	if err := model.Delete(r, &identity); err != nil {
		return web.Fail(err)
	}
	if err := actions.DeleteFromSES(r, &identity); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("identities.index", "workspace", workspace.Slug)
}

// Find is the workspace and its identity that the route names: another workspace's identity isn't found.
func Find(r *web.Request) (models.Workspace, models.Identity, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Identity{}, err
	}
	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")

	return workspace, identity, err
}

func RedirectToShow(workspace *models.Workspace, identity *models.Identity) *web.Response {
	return web.RedirectRoute("identities.show", "workspace", workspace.Slug, "identity", identity.ID)
}
