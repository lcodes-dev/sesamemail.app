package suppressions

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type SuppressAddress struct {
	Email string  `json:"email" transform:"lowercase"`
	Note  *string `json:"note"`
}

func (f *SuppressAddress) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Message(rule.Required, "Enter the address to suppress."), rule.Email, rule.Max(254)),
		rule.Field(&f.Note, rule.Max(500)),
	)
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	tabs, err := workspace.AudienceTabs(r)
	if err != nil {
		return web.Fail(err)
	}
	account, err := accountLists(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("suppressions/Index", inertia.Props{
		"tabs": tabs,
		"suppressions": inertia.Scroll(func(ctx context.Context) (any, error) {
			return models.SuppressionList(workspace.ID).Paginate[models.SuppressionListItem](ctx, r.Page(50))
		}),
		"account":    account,
		"can_manage": canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	origin := models.Origin{CreatedBy: &models.CurrentUser(r).ID}
	if form.Note != nil && strings.TrimSpace(*form.Note) != "" {
		origin.Note = form.Note
	}
	if err := models.Suppress(r, workspace.ID, form.Email, models.Manual, "manual", origin); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", form.Email+" won't get email from this workspace.")

	return web.RedirectRoute("suppressions.index", "workspace", workspace.Slug)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	suppression, err := model.Related[models.Suppression](&workspace, "suppressions").FromRoute(r, "suppression")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &suppression); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", suppression.Email+" can get email again.")

	return web.RedirectRoute("suppressions.index", "workspace", workspace.Slug)
}

type accountList struct {
	Region    string `json:"region"`
	Addresses any    `json:"addresses"`
}

// accountLists shows the AWS account's own SES list, which also blocks sends, including direct ones.
func accountLists(r *web.Request, workspace *models.Workspace) ([]accountList, error) {
	lists := []accountList{}
	connection, err := models.ConnectionOf(r, workspace)
	if err != nil || connection == nil {
		return lists, err
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return nil, err
	}
	regions, err := connection.SortedRegions(r)
	if err != nil {
		return nil, err
	}

	for _, region := range regions {
		addresses, err := driver.AccountSuppressions(r, connection.Target(region.Region))
		if err != nil {
			return nil, err
		}
		lists = append(lists, accountList{region.Region, addresses})
	}

	return lists, nil
}
