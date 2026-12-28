package templates

import (
	"context"
	"regexp"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/markdown"
	"app/models"
)

// MarkdownPreviews show an email while it's being written, before it's saved.
type MarkdownPreviews struct{}

type Writing struct {
	Subject  string `json:"subject"`
	Markdown string `json:"markdown"`
	// HTML is the body of a template that isn't written in Markdown.
	HTML string `json:"html"`
	// Layout is one that isn't saved yet.
	Layout *SaveLayout `json:"layout"`
	Sample string      `json:"sample"`
}

func (f *Writing) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Subject, rule.Max(998)), rule.Field(&f.Markdown, rule.Max(500_000)),
		rule.Field(&f.HTML, rule.Max(1_000_000)), rule.Field(&f.Sample, rule.In("typical", "missing")))
}

func (MarkdownPreviews) Store(r *web.Request) *web.Response {
	workspace, template, err := templateFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Writing]()
	if err != nil {
		return web.Fail(err)
	}

	return previewOf(r, &workspace, form, template.Kind)
}

func previewOf(ctx context.Context, workspace *models.Workspace, writing Writing, kind models.TemplateKind) *web.Response {
	html, err := writing.HTML, error(nil)
	if html == "" {
		layout := workspace.Layout()
		if writing.Layout != nil {
			layout = markdown.Layout(*writing.Layout)
		}
		if html, err = markdown.HTML(writing.Markdown, layout, kind == models.TemplateMarketing); err != nil {
			return web.Fail(err)
		}
	}
	vars := actions.BlankVars()
	if writing.Sample != "missing" {
		if vars, err = actions.SampleVars(ctx, workspace); err != nil {
			return web.Fail(err)
		}
	}
	rendered, err := actions.RenderParts(writing.Subject, html, nil, vars)
	if err != nil {
		return web.JSON(preview{Error: err.Error()})
	}

	return web.JSON(preview{Subject: &rendered.Subject, HTML: &rendered.HTML})
}

// Layout is what goes around every Markdown email of the workspace.
type Layout struct{}

type SaveLayout struct {
	LogoURL   string `json:"logo_url"`
	LogoSize  string `json:"logo_size"`
	LogoAlign string `json:"logo_align"`
	Color     string `json:"color"`
	Footer    string `json:"footer"`
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (f *SaveLayout) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.LogoURL, rule.URL, rule.Max(2048)),
		rule.Field(&f.LogoSize, rule.In("small", "medium", "large")),
		rule.Field(&f.LogoAlign, rule.In("left", "center")),
		rule.Field(&f.Color, rule.Required, rule.Func(func(_ context.Context, field validation.Field) error {
			if !hexColor.MatchString(field.String()) {
				return field.Fail("Write the colour like #1d4ed8.")
			}

			return nil
		})),
		rule.Field(&f.Footer, rule.Max(1000)),
	)
}

func (Layout) Update(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[SaveLayout]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SaveLayout(r, &workspace, markdown.Layout(form)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Layout saved. Every Markdown email uses it now.")

	return web.Back()
}
