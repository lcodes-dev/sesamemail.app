package limitrequests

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

type NewRequest struct {
	Region         string `json:"region"`
	RequestedQuota int32  `json:"requested_quota"`
	UseCase        string `json:"use_case"`
}

func (f *NewRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Region, rule.Required),
		rule.Field(&f.RequestedQuota, rule.Required, rule.Min(1)).Label("daily quota"),
		rule.Field(&f.UseCase, rule.Required, rule.Min(40), rule.Max(5000)).Label("use case"),
	)
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.CreateLimitRequest(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewRequest]()
	if err != nil {
		return web.Fail(err)
	}

	request, err := actions.RequestLimit(r, models.CurrentUser(r), &workspace, actions.LimitAsk{
		Region:         form.Region,
		RequestedQuota: form.RequestedQuota,
		UseCase:        form.UseCase,
	})
	if err != nil {
		return web.Fail(err)
	}
	toast := request.Reference() + " was sent for review."
	if request.Status == models.RequestApproved {
		toast = fmt.Sprintf("Your quota in %s is now %d a day.", request.Region, request.RequestedQuota)
	}
	inertia.Flash(r, "toast", toast)

	return web.RedirectRoute("sending-limits.show", "workspace", workspace.Slug)
}
