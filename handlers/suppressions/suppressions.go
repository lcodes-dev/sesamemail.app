package suppressions

import (
	"context"
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
	"app/onboarding"
)

type Filters struct {
	Q      string                   `json:"q" transform:"lowercase"`
	Reason models.SuppressionReason `json:"reason"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(254)),
		rule.Field(&f.Reason, rule.In("", models.Bounced, models.Complained, models.Manual)),
	)
}

func (f *Filters) apply(q *db.Query) *db.Query {
	if f.Reason != "" {
		q = q.WhereEq("suppressions.reason", f.Reason)
	}
	if f.Q != "" {
		q = q.WhereContains("suppressions.email", f.Q)
	}

	return q
}

func (f *Filters) values() url.Values {
	values := url.Values{}
	if f.Q != "" {
		values.Set("q", f.Q)
	}
	if f.Reason != "" {
		values.Set("reason", string(f.Reason))
	}

	return values
}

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
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	canManageAws, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	var regions []models.ConnectionRegion
	if connection != nil {
		if regions, err = connection.SortedRegions(r); err != nil {
			return web.Fail(err)
		}
	}
	var updatePermissionsURL *string
	if canManageAws && regionsHavePermissionError(regions) {
		if updatePermissionsURL, err = onboarding.UpdatePermissionsURL(r, connection); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("suppressions/Index", inertia.Props{
		"tabs":    inertia.Lazy(func(ctx context.Context) (models.AudienceTabs, error) { return workspace.AudienceTabs(ctx) }),
		"filters": filters,
		"counts": inertia.Lazy(func(ctx context.Context) (models.SuppressionCounts, error) {
			return models.SuppressionCountsOf(ctx, workspace.ID)
		}),
		"suppressions": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := filters.apply(models.SuppressionList(workspace.ID)).Paginate[models.SuppressionListItem](ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(filters.values()), nil
		}),
		"sync_regions": inertia.Lazy(func(ctx context.Context) ([]syncRegion, error) {
			return syncStatuses(ctx, connection, regions)
		}),
		"update_permissions_url": updatePermissionsURL,
	})
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	origin := models.Origin{CreatedBy: &models.CurrentUser(r).ID, Note: form.Note}
	if err := actions.SuppressAddress(r, &workspace, form.Email, models.Manual, "manual", origin); err != nil {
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

	if err := actions.UnsuppressAddress(r, &workspace, &suppression); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", suppression.Email+" can get email again.")

	return web.RedirectRoute("suppressions.index", "workspace", &workspace)
}
