package suppressions

import (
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
	Email string `json:"email" transform:"lowercase"`
}

func (f *SuppressAddress) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)))
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	suppressions, err := model.Related[models.Suppression](&workspace, "suppressions").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	account, err := accountLists(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("suppressions/Index", inertia.Props{
		"suppressions": suppressions,
		"account":      account,
		"can_manage":   canManage,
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
	form, err := r.Validate[SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	if err := models.Suppress(r, workspace.ID, form.Email, models.Manual, "manual", &models.CurrentUser(r).ID); err != nil {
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
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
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

// accountLists shows a BYO account's own SES list, which also blocks sends, including direct ones.
func accountLists(r *web.Request, workspace *models.Workspace) ([]accountList, error) {
	lists := []accountList{}
	if workspace.Mode != models.Byo {
		return lists, nil
	}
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
