package templates

import (
	"fmt"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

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

type row struct {
	ID             uuid.UUID           `json:"id"`
	Name           string              `json:"name"`
	Slug           string              `json:"slug"`
	Kind           models.TemplateKind `json:"kind"`
	DraftNumber    *int                `json:"draft_number"`
	ApprovedNumber *int                `json:"approved_number"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	templates, err := db.Select[row](r,
		`select templates.id, templates.name, templates.slug, templates.kind, templates.updated_at,
		        draft.number as draft_number, approved.number as approved_number
		 from templates
		 left join template_versions draft on draft.id = templates.draft_version_id
		 left join template_versions approved on approved.id = templates.approved_version_id
		 where templates.workspace_id = ?
		 order by templates.name`, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	canEdit, err := auth.Can(r, models.EditMarketing(&workspace))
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
	workspace, template, err := Find(r)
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
	var draft *models.TemplateVersion
	var preview map[string]any
	missing := []actions.MissingField{}
	if template.DraftVersionID != nil {
		version, err := actions.CurrentDraft(r, &template)
		if err != nil {
			return web.Fail(err)
		}
		draft = &version
		vars := actions.BlankVars()
		if options.Sample == "missing" {
			missing, err = actions.MissingFields(r, &workspace, draft)
		} else {
			vars, err = actions.SampleVars(r, &workspace)
		}
		if err != nil {
			return web.Fail(err)
		}
		if rendered, err := actions.RenderVersion(draft, vars); err != nil {
			preview = map[string]any{"error": err.Error()}
		} else {
			preview = map[string]any{"subject": rendered.Subject, "html": rendered.HTML, "text": rendered.Text}
		}
	}
	versions, err := model.Related[models.TemplateVersion](&template, "versions").With("author", "token.oauth_client").OrderByDesc("number").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canEdit, err := auth.Can(r, models.EditMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	canApprove, err := auth.Can(r, models.LaunchMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	ai, err := mcp.Panel(r, models.CurrentUser(r), &workspace)
	if err != nil {
		return web.Fail(err)
	}

	stored, err := model.Related[models.TemplateAsset](&workspace, "template_assets").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	assets := make([]map[string]any, 0, len(stored))
	for _, asset := range stored {
		url, err := storage.Use(models.TemplateAssetDisk).URL(r, asset.Path)
		if err != nil {
			return web.Fail(err)
		}
		assets = append(assets, map[string]any{"id": asset.ID, "filename": asset.Filename, "url": url, "bytes": asset.Bytes})
	}

	return inertia.Render("templates/Show", inertia.Props{
		"assets":      assets,
		"template":    template,
		"draft":       draft,
		"versions":    versions,
		"preview":     preview,
		"sample":      options.Sample,
		"missing":     missing,
		"can_edit":    canEdit,
		"can_approve": canApprove,
		"ai":          ai,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditMarketing(&workspace)); err != nil {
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

	return RedirectToShow(&workspace, &template)
}

func Update(r *web.Request) *web.Response {
	workspace, template, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditMarketing(&workspace)); err != nil {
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

	return RedirectToShow(&workspace, &template)
}

func Destroy(r *web.Request) *web.Response {
	workspace, template, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &template); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", template.Name+" deleted.")

	return web.RedirectRoute("templates.index", "workspace", workspace.Slug)
}

// Find is the workspace and the template of it that the route names.
func Find(r *web.Request) (models.Workspace, models.Template, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Template{}, err
	}
	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")

	return workspace, template, err
}

func RedirectToShow(workspace *models.Workspace, template *models.Template) *web.Response {
	return web.RedirectRoute("templates.show", "workspace", workspace.Slug, "template", template.ID.String())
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
