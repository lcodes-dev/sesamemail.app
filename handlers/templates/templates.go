package templates

import (
	"context"
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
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
	workspace := access.Workspace(r)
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
	workspace, template, err := templateFromRoute(r)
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

	assets, err := actions.TemplateAssetsOf(r, &workspace)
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

type preview struct {
	Subject *string `json:"subject,omitempty"`
	HTML    *string `json:"html,omitempty"`
	Text    *string `json:"text,omitempty"`
	Error   string  `json:"error,omitempty"`
}

// previewedDraft is the template's draft rendered with the sample the editor picked, and, for the "missing" sample,
// the fields some subscribed contacts have no value for.
type previewedDraft struct {
	version *models.TemplateVersion
	preview *preview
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
		draft.preview = &preview{Error: err.Error()}
	} else {
		draft.preview = &preview{Subject: &rendered.Subject, HTML: &rendered.HTML, Text: rendered.Text}
	}

	return draft, nil
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewTemplate]()
	if err != nil {
		return web.Fail(err)
	}

	template, _, err := actions.CreateTemplate(r, &workspace, actions.Author{User: models.CurrentUser(r)}, actions.NewTemplate{
		Name:  form.Name,
		Kind:  form.Kind,
		Draft: actions.StarterDraft(form.Kind),
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}

func Update(r *web.Request) *web.Response {
	workspace, template, err := templateFromRoute(r)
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

	draft := actions.Draft{Subject: form.Subject, HTML: form.HTML, Text: form.Text, Note: form.Note}
	version, err := actions.SaveVersion(r, &template, draft, actions.Author{User: models.CurrentUser(r)})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Saved as v%d.", version.Number))

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}

func Destroy(r *web.Request) *web.Response {
	workspace, template, err := templateFromRoute(r)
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

	return web.RedirectRoute("templates.index", "workspace", &workspace)
}

func templateFromRoute(r *web.Request) (models.Workspace, models.Template, error) {
	workspace := access.Workspace(r)
	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")

	return workspace, template, err
}
