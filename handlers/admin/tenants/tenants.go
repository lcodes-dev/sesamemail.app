package tenants

import (
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/billing"
	"app/models"
)

type NewTenant struct {
	Name       string `json:"name"`
	Region     string `json:"region"`
	OwnerEmail string `json:"owner_email"`
}

func (f *NewTenant) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Region, rule.Required),
		rule.Field(&f.OwnerEmail, rule.Required, rule.Email, rule.Max(255)).Label("owner email"),
	)
}

// Index lists every tenant, or when none can exist yet, the account that could serve them and what serving it
// takes on.
func Index(r *web.Request) *web.Response {
	tenants, err := models.TenantTrafficOf(r)
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ServingConnection(r)
	serving := err == nil
	if db.IsNotFound(err) {
		connection, err = model.Query[models.AwsConnection]().WhereEq("status", models.ConnectionReady).First(r)
	}
	var account map[string]any
	regions, production := []string{}, []string{}
	if err == nil {
		sorted, err := connection.SortedRegions(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, region := range sorted {
			regions = append(regions, region.Region)
			if region.Status == models.RegionProduction {
				production = append(production, region.Region)
			}
		}
		account = map[string]any{"id": connection.ID, "account_id": connection.AccountID, "regions": regions}
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}
	canOperate, err := auth.Can(r, models.OperatePlatform())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/tenants/Index", inertia.Props{
		"tenants":            tenants,
		"serving":            serving,
		"billing":            billing.Enabled(r),
		"account":            account,
		"production_regions": production,
		"statement":          models.OperatorStatement,
		"statement_version":  models.OperatorStatementVersion,
		"can_operate":        canOperate,
	})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.OperatePlatform()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewTenant]()
	if err != nil {
		return web.Fail(err)
	}

	connection, err := models.ServingConnection(r)
	if db.IsNotFound(err) {
		return web.Fail(actions.Invalid("region", "Turn on tenant serving for an AWS account first."))
	} else if err != nil {
		return web.Fail(err)
	}
	production, err := productionRegions(r, &connection)
	if err != nil {
		return web.Fail(err)
	}
	i := slices.IndexFunc(production, func(region models.ConnectionRegion) bool { return region.Region == form.Region })
	if i < 0 {
		return web.Fail(actions.Invalid("region", form.Region+" can't take tenants yet."))
	}

	workspace, err := actions.CreateTenant(r, models.CurrentUser(r), &connection, actions.NewTenant{
		Name:       form.Name,
		Region:     &production[i],
		OwnerEmail: form.OwnerEmail,
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", workspace.Name+" was created and its owner invited.")

	return web.RedirectRoute("admin.tenants.index")
}

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	workspaceRegions, err := model.Related[models.WorkspaceRegion](&workspace, "regions").With("connection_region").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions := make([]map[string]any, len(workspaceRegions))
	for i, region := range workspaceRegions {
		sent, err := region.Sent24h(r)
		if err != nil {
			return web.Fail(err)
		}
		regions[i] = map[string]any{
			"region":                region.Region,
			"status":                region.Status,
			"provision_error":       region.ProvisionError,
			"ses_tenant_name":       region.SesTenantName,
			"ses_tenant_aws_status": region.SesTenantAwsStatus,
			"daily_quota":           region.DailyQuota,
			"sent_24h":              sent,
			"max_24h":               region.ConnectionRegion.Max24h,
		}
	}
	memberships, err := model.Related[models.Membership](&workspace, "memberships").With("user").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	members := make([]map[string]any, len(memberships))
	for i, membership := range memberships {
		members[i] = map[string]any{
			"name":   membership.User.Name,
			"email":  membership.User.Email,
			"role":   membership.Role,
			"status": membership.Status,
		}
	}
	canOperate, err := auth.Can(r, models.OperatePlatform())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/tenants/Show", inertia.Props{
		"tenant": map[string]any{
			"slug":           workspace.Slug,
			"name":           workspace.Name,
			"mode":           workspace.Mode,
			"sending_status": workspace.SendingStatus,
			"status_note":    workspace.StatusNote,
			"created_at":     workspace.CreatedAt,
		},
		"regions":     regions,
		"members":     members,
		"can_operate": canOperate,
	})
}

// RedirectToShow goes back to the tenant's admin page.
func RedirectToShow(workspace *models.Workspace) *web.Response {
	return web.RedirectRoute("admin.tenants.show", "workspace", workspace.Slug)
}

func productionRegions(r *web.Request, connection *models.AwsConnection) ([]models.ConnectionRegion, error) {
	regions, err := connection.SortedRegions(r)

	return slices.DeleteFunc(regions, func(region models.ConnectionRegion) bool {
		return region.Status != models.RegionProduction
	}), err
}
