package templates

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/mcp"
	"app/models"
)

type NewTemplate struct {
	Name string              `json:"name"`
	Kind models.TemplateKind `json:"kind"`
}

func (f *NewTemplate) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.TemplateMarketing, models.TemplateTransactional)),
	)
}

type SaveVersion struct {
	Subject string  `json:"subject"`
	HTML    string  `json:"html"`
	Text    *string `json:"text"`
	Note    *string `json:"note"`
}

func (f *SaveVersion) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Subject, rule.Required, rule.Max(998)),
		rule.Field(&f.HTML, rule.Required, rule.Max(1_000_000)),
		rule.Field(&f.Text, rule.Max(1_000_000)),
		rule.Field(&f.Note, rule.Max(1000)),
	)
}

// PreviewOptions picks whose data the preview shows: a typical contact, or ("missing") one with every field empty.
type PreviewOptions struct {
	Sample string `json:"sample"`
}

func (f *PreviewOptions) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Sample, rule.In("typical", "missing")))
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	templates, err := models.TemplateListOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	canEdit, err := auth.Can(r, models.EditTemplates(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	ai, err := mcp.Panel(r, models.CurrentUser(r), &workspace)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("templates/Index", inertia.Props{"templates": templates, "can_edit": canEdit, "ai": ai})
}

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")
	if err != nil {
		return web.Fail(err)
	}
	options, err := r.Query[PreviewOptions]()
	if err != nil {
		return web.Fail(err)
	}
	if options.Sample == "" {
		options.Sample = "typical"
	}
	draft, err := draftPreview(r, &workspace, &template, options.Sample)
	if err != nil {
		return web.Fail(err)
	}
	versions, err := model.Related[models.TemplateVersion](&template, "versions").With("author", "token.oauth_client").OrderByDesc("number").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canEdit, err := auth.Can(r, models.EditTemplates(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	ai, err := mcp.Panel(r, models.CurrentUser(r), &workspace)
	if err != nil {
		return web.Fail(err)
	}

	assets, err := assetsOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("templates/Show", inertia.Props{
		"assets":   assets,
		"template": template,
		"draft":    draft.version,
		"versions": versions,
		"preview":  draft.preview,
		"sample":   options.Sample,
		"missing":  draft.missing,
		"can_edit": canEdit,
		"ai":       ai,
	})
}

// previewedDraft is the template's draft rendered with the sample the editor picked, and, for the "missing" sample,
// the fields some subscribed contacts have no value for.
type previewedDraft struct {
	version *models.TemplateVersion
	preview map[string]any
	missing []actions.MissingField
}

func draftPreview(ctx context.Context, workspace *models.Workspace, template *models.Template, sample string) (previewedDraft, error) {
	draft := previewedDraft{missing: []actions.MissingField{}}
	if template.DraftVersionID == nil {
		return draft, nil
	}
	version, err := actions.CurrentDraft(ctx, template)
	if err != nil {
		return draft, err
	}
	draft.version = &version
	vars := actions.BlankVars()
	if sample == "missing" {
		draft.missing, err = actions.MissingFields(ctx, workspace, &version)
	} else {
		vars, err = actions.SampleVars(ctx, workspace)
	}
	if err != nil {
		return draft, err
	}
	if rendered, err := actions.RenderVersion(&version, vars); err != nil {
		draft.preview = map[string]any{"error": err.Error()}
	} else {
		draft.preview = map[string]any{"subject": rendered.Subject, "html": rendered.HTML, "text": rendered.Text}
	}

	return draft, nil
}

func assetsOf(ctx context.Context, workspace *models.Workspace) ([]map[string]any, error) {
	stored, err := model.Related[models.TemplateAsset](workspace, "template_assets").Latest("created_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	assets := make([]map[string]any, 0, len(stored))
	for _, asset := range stored {
		url, err := storage.Use(models.TemplateAssetDisk).URL(ctx, asset.Path)
		if err != nil {
			return nil, err
		}
		assets = append(assets, map[string]any{"id": asset.ID, "filename": asset.Filename, "url": url, "bytes": asset.Bytes})
	}

	return assets, nil
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewTemplate]()
	if err != nil {
		return web.Fail(err)
	}

	slug, err := actions.UniqueTemplateSlug(r, &workspace, form.Name)
	if err != nil {
		return web.Fail(err)
	}
	template := models.Template{WorkspaceID: workspace.ID, Name: form.Name, Slug: slug, Kind: form.Kind}
	if err := model.Create(r, &template); err != nil {
		return web.Fail(err)
	}
	if _, err := actions.SaveVersion(r, &template, starter(form.Kind), actions.Author{User: auth.User[models.User](r)}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}

func Update(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveVersion]()
	if err != nil {
		return web.Fail(err)
	}

	draft := actions.Draft{Subject: form.Subject, HTML: form.HTML, Note: form.Note}
	if form.Text != nil && strings.TrimSpace(*form.Text) != "" {
		draft.Text = form.Text
	}
	version, err := actions.SaveVersion(r, &template, draft, actions.Author{User: auth.User[models.User](r)})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Saved as v%d.", version.Number))

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &template); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", template.Name+" deleted.")

	return web.RedirectRoute("templates.index", "workspace", workspace.Slug)
}

func starter(kind models.TemplateKind) actions.Draft {
	footer := ""
	if kind == models.TemplateMarketing {
		footer = "\n<p><a href=\"{{ unsubscribe_url }}\">Unsubscribe</a></p>"
	}

	return actions.Draft{
		Subject: `Hello {{ first_name | default("there") }}`,
		HTML:    "<p>Hi {{ first_name | default(\"there\") }},</p>\n<p>Write your email here.</p>" + footer + "\n",
	}
}
