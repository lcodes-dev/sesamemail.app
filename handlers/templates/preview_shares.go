package templates

import (
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type PreviewShares struct{}

// Store makes a read-only link to the draft that works for a week, for people without a Sesame account.
func (PreviewShares) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if template.DraftVersionID == nil {
		return web.Abort(404)
	}

	url, err := urls.TemporarySignedRoute(r, "preview-shares.show", 7*24*time.Hour, "template_version", template.DraftVersionID.String())
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "share_url", url)

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}

// Show renders for a made-up contact, so a shared link never shows a real contact's data. The page has no scripts,
// and the email renders in a sandboxed frame under the page's strict policy.
func (PreviewShares) Show(r *web.Request) *web.Response {
	version, err := model.FromRoute[models.TemplateVersion](r, "template_version")
	if err != nil {
		return web.Fail(err)
	}
	rendered, err := actions.RenderVersion(&version, actions.ExampleVars())
	if err != nil {
		return web.Fail(err)
	}

	return web.View("preview-share", map[string]any{"Subject": rendered.Subject, "HTML": rendered.HTML, "Version": version.Number}).
		WithHeader("Content-Security-Policy", "default-src 'none'; img-src https: data:; style-src 'unsafe-inline'; frame-ancestors 'none'").
		WithHeader("X-Robots-Tag", "noindex").
		WithHeader("Referrer-Policy", "no-referrer")
}
