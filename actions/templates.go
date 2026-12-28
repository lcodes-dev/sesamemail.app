package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"uuid"

	"app/markdown"
	"app/models"
)

// MaxTemplateAssetBytes is the upload size cap shared by the template editor and MCP.
const MaxTemplateAssetBytes = 5 << 20

var allowedTemplateAssetMIMEs = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// AllowedTemplateAssetMIME reports whether contentType is an image format templates accept.
func AllowedTemplateAssetMIME(contentType string) bool {
	return slices.Contains(allowedTemplateAssetMIMEs, contentType)
}

type NewTemplate struct {
	Name   string
	Kind   models.TemplateKind
	Format models.TemplateFormat
	Draft  Draft
}

type TemplateAssetView struct {
	ID       uuid.UUID `json:"id"`
	Filename string    `json:"filename"`
	URL      string    `json:"url"`
	Bytes    int64     `json:"bytes"`
}

type Draft struct {
	Subject string
	HTML    string
	Text    *string
	// Markdown is what a Markdown template's HTML is made from; HTML is ignored then.
	Markdown *string
	Note     *string
}

// Author is who saved a version: a person in Sesame, or an AI harness by its token. Zero for seeds and tests.
type Author struct {
	User  *models.User
	Token *models.PersonalAccessToken
}

// StarterDraft is the default first version of a template created from the editor.
func StarterDraft(kind models.TemplateKind, format models.TemplateFormat) Draft {
	if format == models.FormatMarkdown {
		return Draft{
			Subject:  `Hello {{ first_name | default("there") }}`,
			Markdown: new("Hi {{ first_name | default(\"there\") }},\n\nWrite your email here.\n"),
		}
	}
	footer := ""
	if kind == models.TemplateMarketing {
		footer = "\n<p><a href=\"{{ unsubscribe_url }}\">Unsubscribe</a></p>"
	}

	return Draft{
		Subject: `Hello {{ first_name | default("there") }}`,
		HTML:    "<p>Hi {{ first_name | default(\"there\") }},</p>\n<p>Write your email here.</p>" + footer + "\n",
	}
}

// CreateTemplate creates a template and saves its first draft version in one transaction.
func CreateTemplate(ctx context.Context, workspace *models.Workspace, author Author, input NewTemplate) (template models.Template, version models.TemplateVersion, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		slug, err := uniqueTemplateSlug(ctx, workspace, input.Name)
		if err != nil {
			return err
		}
		template = models.Template{
			WorkspaceID: workspace.ID,
			Name:        input.Name,
			Slug:        slug,
			Kind:        input.Kind,
			Format:      input.Format,
		}
		if err := model.Create(ctx, &template); err != nil {
			return err
		}
		version, err = saveVersion(ctx, &template, input.Draft, author)

		return err
	})

	return template, version, err
}

// SaveVersion saves the draft as the template's next version, unless nothing changed. The template's row is locked
// while the version is numbered, so two saves at once never take the same number.
func SaveVersion(ctx context.Context, template *models.Template, draft Draft, author Author) (version models.TemplateVersion, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Template]().WhereEq("id", template.ID).LockForNoKeyUpdate().First(ctx)
		if err != nil {
			return err
		}
		*template = locked
		version, err = saveVersion(ctx, template, draft, author)

		return err
	})

	return version, err
}

func saveVersion(ctx context.Context, template *models.Template, draft Draft, author Author) (models.TemplateVersion, error) {
	if draft.Text != nil && strings.TrimSpace(*draft.Text) == "" {
		draft.Text = nil
	}
	current, err := CurrentDraft(ctx, template)
	if err != nil {
		return current, err
	}
	if template.Format == models.FormatMarkdown {
		if draft.HTML, err = htmlOf(ctx, template, draft.Markdown); err != nil {
			return current, err
		}
	} else {
		draft.Markdown = nil
	}
	if template.DraftVersionID != nil && current.Subject == draft.Subject && current.HTML == draft.HTML &&
		models.EqualString(current.Text, draft.Text) && models.EqualString(current.Markdown, draft.Markdown) {
		return current, nil
	}

	lint, err := Lint(ctx, template, draft.Subject, draft.HTML, draft.Text)
	if err != nil {
		return current, err
	}
	next, err := nextVersion(ctx, template)
	if err != nil {
		return current, err
	}
	version := models.TemplateVersion{
		TemplateID:  template.ID,
		WorkspaceID: template.WorkspaceID,
		Number:      next,
		Subject:     draft.Subject,
		HTML:        draft.HTML,
		Text:        draft.Text,
		Markdown:    draft.Markdown,
		Source:      models.SourceUI,
		Note:        draft.Note,
		Lint:        db.JSON[[]models.LintIssue]{V: lint},
	}
	switch {
	case author.Token != nil:
		version.Source, version.CreatedByUser, version.CreatedByToken = models.SourceMCP, &author.Token.UserID, &author.Token.ID
	case author.User != nil:
		version.CreatedByUser = &author.User.ID
	}
	if err := model.Create(ctx, &version); err != nil {
		return version, err
	}

	if author.User != nil || author.Token != nil {
		// An issue made from a feed and still waiting for review goes out with the edits made during it.
		_, err := model.Query[models.Campaign]().
			WhereEq("template_version_id", current.ID).WhereNotNull("feed_id").WhereEq("status", models.CampaignDraft).
			Update(ctx, db.Values{"template_version_id": version.ID})
		if err != nil {
			return version, err
		}
	}

	return version, model.Update(ctx, template, db.Values{"draft_version_id": version.ID})
}

// htmlOf puts a Markdown template's text in the workspace's layout.
func htmlOf(ctx context.Context, template *models.Template, source *string) (string, error) {
	if source == nil || strings.TrimSpace(*source) == "" {
		return "", Invalid("markdown", "Write something first.")
	}
	workspace, err := model.Find[models.Workspace](ctx, template.WorkspaceID)
	if err != nil {
		return "", err
	}

	return markdown.HTML(*source, workspace.Layout(), template.Kind == models.TemplateMarketing)
}

func nextVersion(ctx context.Context, template *models.Template) (int, error) {
	highest, err := model.Related[models.TemplateVersion](template, "versions").Max[*int](ctx, "number")
	if err != nil || highest == nil {
		return 1, err
	}

	return *highest + 1, nil
}

func CurrentDraft(ctx context.Context, template *models.Template) (models.TemplateVersion, error) {
	if template.DraftVersionID == nil {
		return models.TemplateVersion{}, nil
	}

	return model.Find[models.TemplateVersion](ctx, *template.DraftVersionID)
}

// Approve lets campaigns use the version. Without a user it's an issue of a feed that sends on its own.
func Approve(ctx context.Context, template *models.Template, version *models.TemplateVersion, user *models.User) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		approval := models.TemplateApproval{TemplateID: template.ID, TemplateVersionID: version.ID}
		if user != nil {
			approval.ApprovedBy = &user.ID
		}
		if err := model.Create(ctx, &approval); err != nil {
			return err
		}

		if err := model.Update(ctx, template, db.Values{"approved_version_id": version.ID}); err != nil {
			return err
		}

		return StartLinkCheck(ctx, version)
	})
}

// WriteEmail saves an email written where it's used and approves it at once. Without a template it makes a new one.
func WriteEmail(ctx context.Context, workspace *models.Workspace, user *models.User, template *models.Template, email NewTemplate) (version models.TemplateVersion, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		author := Author{User: user}
		if template == nil {
			var made models.Template
			made, version, err = CreateTemplate(ctx, workspace, author, email)
			template = &made
		} else {
			version, err = SaveVersion(ctx, template, email.Draft, author)
		}
		if err != nil {
			return err
		}
		for _, issue := range version.Lint.V {
			if issue.Level == models.LintError {
				return Invalid("markdown", issue.Message)
			}
		}
		if template.ApprovedVersionID != nil && *template.ApprovedVersionID == version.ID {
			return nil
		}

		return Approve(ctx, template, &version, user)
	})

	return version, err
}

// SaveLayout changes the look of the workspace's Markdown emails: the ones people write from now on, and every version
// that can still go out.
func SaveLayout(ctx context.Context, workspace *models.Workspace, layout markdown.Layout) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, workspace, db.Values{"email_layout": db.NewJSON(layout)}); err != nil {
			return err
		}
		templates, err := model.Related[models.Template](workspace, "templates").WhereEq("format", models.FormatMarkdown).Get(ctx)
		if err != nil {
			return err
		}
		for i := range templates {
			versions, err := model.Related[models.TemplateVersion](&templates[i], "versions").WhereNotNull("markdown").
				WhereRaw(`(id in (?, ?)
					or exists (select 1 from campaigns where template_version_id = template_versions.id and status in ('draft', 'scheduled'))
					or exists (select 1 from automations where workspace_id = template_versions.workspace_id
					           and jsonb_path_exists(draft, '$.**.template_version_id ? (@ == $id)', jsonb_build_object('id', template_versions.id)))
					or exists (select 1 from automation_versions join automations on automations.id = automation_versions.automation_id
					           where automations.workspace_id = template_versions.workspace_id
					           and jsonb_path_exists(flow, '$.**.template_version_id ? (@ == $id)', jsonb_build_object('id', template_versions.id))))`,
					templates[i].DraftVersionID, templates[i].ApprovedVersionID).Get(ctx)
			if err != nil {
				return err
			}
			for j := range versions {
				if err := applyLayout(ctx, &templates[i], &versions[j], layout); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

func applyLayout(ctx context.Context, template *models.Template, version *models.TemplateVersion, layout markdown.Layout) error {
	html, err := markdown.HTML(*version.Markdown, layout, template.Kind == models.TemplateMarketing)
	if err != nil {
		return err
	}
	lint, err := Lint(ctx, template, version.Subject, html, version.Text)
	if err != nil {
		return err
	}

	return model.Update(ctx, version, db.Values{"html": html, "lint": db.NewJSON(lint)})
}

// AssetView is an uploaded image with the address emails load it from.
func AssetView(ctx context.Context, asset *models.TemplateAsset) (TemplateAssetView, error) {
	link, err := storage.Use(models.TemplateAssetDisk).URL(ctx, asset.Path)
	if err != nil {
		return TemplateAssetView{}, err
	}
	// A local disk goes by the address the dashboard is open at, which may only work on this machine.
	if path, local := strings.CutPrefix(link, urls.To(ctx, "/")); local {
		link = strings.TrimRight(config.From(ctx).App.URL, "/") + "/" + path
	}

	return TemplateAssetView{ID: asset.ID, Filename: asset.Filename, URL: link, Bytes: asset.Bytes}, nil
}

// TemplateAssetsOf lists the workspace's uploaded template images, newest first, with their public URLs.
func TemplateAssetsOf(ctx context.Context, workspace *models.Workspace) ([]TemplateAssetView, error) {
	stored, err := model.Related[models.TemplateAsset](workspace, "template_assets").Latest("created_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	assets := make([]TemplateAssetView, 0, len(stored))
	for i := range stored {
		asset, err := AssetView(ctx, &stored[i])
		if err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}

	return assets, nil
}

// StoreAsset keeps an image for templates, once per workspace however often it's uploaded.
func StoreAsset(ctx context.Context, workspace *models.Workspace, filename, contentType string, content []byte, uploader uuid.UUID) (models.TemplateAsset, error) {
	digest := models.HashBytes(content)
	asset, err := model.Related[models.TemplateAsset](workspace, "template_assets").WhereEq("sha256", digest).First(ctx)
	if !db.IsNotFound(err) {
		return asset, err
	}

	extension, _ := strings.CutPrefix(contentType, "image/")
	path := fmt.Sprintf("template-assets/%s/%s.%s", workspace.ID, digest, extension)
	if err := storage.Use(models.TemplateAssetDisk).Put(ctx, path, content); err != nil {
		return asset, err
	}
	name := []rune(filename)
	asset = models.TemplateAsset{
		WorkspaceID: workspace.ID,
		Path:        path,
		Filename:    string(name[:min(len(name), 255)]),
		ContentType: contentType,
		Bytes:       int64(len(content)),
		SHA256:      digest,
		CreatedBy:   &uploader,
	}

	return asset, model.Create(ctx, &asset)
}

// UniqueTemplateSlug is the name /v1/send uses for the template: its name, numbered when another template has it.
func uniqueTemplateSlug(ctx context.Context, workspace *models.Workspace, name string) (string, error) {
	base := str.Slug(name)
	if base == "" {
		base = "template"
	}
	slug := base
	for n := 2; ; n++ {
		taken, err := model.Related[models.Template](workspace, "templates").WhereEq("slug", slug).Exists(ctx)
		if err != nil || !taken {
			return slug, err
		}
		slug = fmt.Sprintf("%s-%d", base, n)
	}
}
