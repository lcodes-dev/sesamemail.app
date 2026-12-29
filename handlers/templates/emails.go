package templates

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/markdown"
	"app/models"
)

// Emails are written in place, in a campaign or an automation, and ready to use once saved. Each one is a version of a
// Markdown template.
type Emails struct{}

type WrittenEmail struct {
	// Name is the template's, and the subject when it's left out.
	Name     string              `json:"name"`
	Kind     models.TemplateKind `json:"kind"`
	Subject  string              `json:"subject"`
	Markdown string              `json:"markdown"`
}

func (f *WrittenEmail) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.TemplateMarketing, models.TemplateTransactional)),
		rule.Field(&f.Subject, rule.Required.Message("Give it a subject."), rule.Max(998)),
		rule.Field(&f.Markdown, rule.Required.Message("Write something first."), rule.Max(500_000)),
	)
}

func (f *WrittenEmail) template() actions.NewTemplate {
	name := []rune(f.Name)
	if len(name) == 0 {
		name = []rune(f.Subject)
	}

	return actions.NewTemplate{
		Name: string(name[:min(len(name), 255)]), Kind: f.Kind, Format: models.FormatMarkdown,
		Draft: actions.Draft{Subject: f.Subject, Markdown: &f.Markdown},
	}
}

type editable struct {
	Subject string `json:"subject"`
	// HTML is the text formatted for the editor, or nil when the template is written in HTML.
	HTML *string `json:"html"`
}

func (Emails) Show(r *web.Request) *web.Response {
	version, _, err := emailFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	email := editable{Subject: version.Subject}
	if version.Markdown != nil {
		html, err := markdown.Editable(*version.Markdown)
		if err != nil {
			return web.Fail(err)
		}
		email.HTML = &html
	}

	return web.JSON(email)
}

func (Emails) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[WrittenEmail]()
	if err != nil {
		return web.Fail(err)
	}
	version, err := actions.WriteEmail(r, &workspace, models.CurrentUser(r), nil, form.template())
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "email_version_id", version.ID)

	return web.Back()
}

func (Emails) Update(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	_, template, err := emailFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[WrittenEmail]()
	if err != nil {
		return web.Fail(err)
	}
	if template.Format != models.FormatMarkdown {
		return web.Invalid("markdown", "This email is written in HTML. Change it under Templates.")
	}
	version, err := actions.WriteEmail(r, &workspace, models.CurrentUser(r), &template, form.template())
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "email_version_id", version.ID)

	return web.Back()
}

func emailFromRoute(r *web.Request) (version models.TemplateVersion, template models.Template, err error) {
	workspace := access.Workspace(r)
	version, err = model.Query[models.TemplateVersion]().WhereEq("workspace_id", workspace.ID).FromRoute(r, "email")
	if err != nil {
		return version, template, err
	}
	template, err = model.Find[models.Template](r, version.TemplateID)

	return version, template, err
}

// EmailPreviews show an email while it's being written, before there is a template.
type EmailPreviews struct{}

type NewWriting struct {
	Subject  string              `json:"subject"`
	Markdown string              `json:"markdown"`
	Sample   string              `json:"sample"`
	Kind     models.TemplateKind `json:"kind"`
}

func (f *NewWriting) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Subject, rule.Max(998)),
		rule.Field(&f.Markdown, rule.Max(500_000)),
		rule.Field(&f.Sample, rule.In("typical", "missing")),
		rule.Field(&f.Kind, rule.In(models.TemplateMarketing, models.TemplateTransactional)),
	)
}

func (EmailPreviews) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[NewWriting]()
	if err != nil {
		return web.Fail(err)
	}

	return previewOf(r, &workspace, Writing{Subject: form.Subject, Markdown: form.Markdown, Sample: form.Sample}, form.Kind)
}
