package campaigns

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type LinkChecks struct{}

func (LinkChecks) Store(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	version, err := model.Find[models.TemplateVersion](r, campaign.TemplateVersionID)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.StartLinkCheck(r, &version); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
