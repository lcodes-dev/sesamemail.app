package tenantquotas

import (
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Quota struct {
	Region string `json:"region"`
	Quota  int32  `json:"quota"`
}

func (f *Quota) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Region, rule.Required),
		rule.Field(&f.Quota, rule.Required, rule.Min(1)),
	)
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperatePlatform()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Quota]()
	if err != nil {
		return web.Fail(err)
	}
	region, err := model.Related[models.WorkspaceRegion](&workspace, "regions").WhereEq("region", form.Region).First(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.SetQuota(r, &workspace, &region, form.Quota); err != nil {
		return web.Fail(err)
	}
	admin := models.CurrentUser(r)
	_, err = models.Audit{
		ActorType:   models.ActorPlatformAdmin,
		ActorID:     &admin.ID,
		Action:      "tenant.quota_changed",
		WorkspaceID: &workspace.ID,
		TargetType:  "workspace_region",
		TargetID:    region.ID.String(),
		Summary:     map[string]any{"region": form.Region, "quota": form.Quota},
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("%s can now send %d a day in %s.", workspace.Name, form.Quota, form.Region))

	return web.RedirectRoute("admin.tenants.show", "workspace", &workspace)
}
