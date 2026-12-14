package suppressions

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/aws"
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
	workspace := access.Workspace(r)

	return inertia.Render("suppressions/Index", inertia.Props{
		"tabs": inertia.Lazy(func(ctx context.Context) (models.AudienceTabs, error) {
			return workspace.AudienceTabs(ctx)
		}),
		"suppressions": inertia.Scroll(func(ctx context.Context) (any, error) {
			return models.SuppressionList(workspace.ID).Paginate[models.SuppressionListItem](ctx, r.Page(50))
		}),
		"account": inertia.Lazy(func(ctx context.Context) ([]accountList, error) {
			return accountLists(ctx, &workspace)
		}),
		"can_manage": inertia.Lazy(func(ctx context.Context) (bool, error) {
			return auth.Can(ctx, models.ManageMarketing(&workspace))
		}),
	})
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	origin := models.Origin{CreatedBy: &models.CurrentUser(r).ID, Note: form.Note}
	if err := models.Suppress(r, workspace.ID, form.Email, models.Manual, "manual", origin); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", form.Email+" won't get email from this workspace.")

	return web.RedirectRoute("suppressions.index", "workspace", &workspace)
}

func Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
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

	return web.RedirectRoute("suppressions.index", "workspace", &workspace)
}

type accountList struct {
	Region    string                   `json:"region"`
	Addresses []aws.AccountSuppression `json:"addresses"`
}

// accountLists shows the AWS account's own SES list, which also blocks sends, including direct ones.
func accountLists(ctx context.Context, workspace *models.Workspace) ([]accountList, error) {
	lists := []accountList{}
	connection, err := models.ConnectionOf(ctx, workspace)
	if err != nil || connection == nil {
		return lists, err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	regions, err := connection.SortedRegions(ctx)
	if err != nil {
		return nil, err
	}

	for _, region := range regions {
		addresses, err := driver.AccountSuppressions(ctx, connection.Target(region.Region))
		if err != nil {
			return nil, err
		}
		lists = append(lists, accountList{region.Region, addresses})
	}

	return lists, nil
}
