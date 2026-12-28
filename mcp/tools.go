package mcp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/actions"
	"app/models"
)

type inWorkspace struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"Optional: the workspace the app was connected to is used when you leave it out."`
}

type templateRef struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"Optional: the workspace the app was connected to is used when you leave it out."`
	Template  string `json:"template" jsonschema:"The template's slug, from list_templates."`
}

type content struct {
	Subject  string  `json:"subject" jsonschema:"The subject line. Jinja, like the body: {{ first_name }}."`
	HTML     string  `json:"html,omitempty" jsonschema:"The HTML body. Marketing emails need an {{ unsubscribe_url }} link."`
	Markdown *string `json:"markdown,omitempty" jsonschema:"The body in Markdown instead of HTML. Sesame adds the workspace's logo, colors and footer, with the unsubscribe link. A button is [Text]{.button}(https://…). A template stays in the format it was created in."`
	Text     *string `json:"text,omitempty" jsonschema:"An optional plain-text body."`
	Note     *string `json:"note,omitempty" jsonschema:"What was asked for, in a sentence. People see it next to the version in Sesame."`
}

func (c content) draft() actions.Draft {
	return actions.Draft{Subject: c.Subject, HTML: c.HTML, Markdown: c.Markdown, Text: c.Text, Note: c.Note}
}

func (c content) format() models.TemplateFormat {
	if c.Markdown != nil {
		return models.FormatMarkdown
	}

	return models.FormatHTML
}

// fits says why content can't be saved on a template written in the format, or nil.
func (c content) fits(format models.TemplateFormat) error {
	switch {
	case c.format() != format && format == models.FormatMarkdown:
		return refusal("This template is written in Markdown: send markdown instead of html.")
	case c.format() != format:
		return refusal("This template is written in HTML: send html instead of markdown.")
	case format == models.FormatHTML && strings.TrimSpace(c.HTML) == "":
		return refusal("Send the body as html or markdown.")
	}

	return nil
}

type newTemplate struct {
	inWorkspace
	Name string              `json:"name" jsonschema:"What people in Sesame call it, such as \"Spring sale\"."`
	Kind models.TemplateKind `json:"kind" jsonschema:"\"marketing\" for campaigns to lists, \"transactional\" for one-off emails an app sends."`
	content
}

type edit struct {
	templateRef
	content
}

type preview struct {
	templateRef
	Contact string `json:"contact,omitempty" jsonschema:"Render for this contact's email address instead of the sample contact."`
}

type lintRequest struct {
	templateRef
	Subject *string `json:"subject,omitempty" jsonschema:"Content to check before saving it: the subject line. Leave content out to check the current draft."`
	HTML    *string `json:"html,omitempty" jsonschema:"Content to check before saving it: the HTML body."`
	Text    *string `json:"text,omitempty" jsonschema:"Content to check before saving it: the plain-text body."`
}

type upload struct {
	inWorkspace
	Filename string `json:"filename" jsonschema:"The image's file name, such as \"hero.png\"."`
	Data     string `json:"data" jsonschema:"The image file, base64-encoded. PNG, JPEG, GIF or WebP, up to 5 MB."`
}

type workspaceItem struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type workspacesResponse struct {
	Workspaces []workspaceItem `json:"workspaces"`
}

type templateSummary struct {
	Slug            string              `json:"slug"`
	Name            string              `json:"name"`
	Kind            models.TemplateKind `json:"kind"`
	DraftVersion    *int                `json:"draft_version"`
	ApprovedVersion *int                `json:"approved_version"`
}

type templatesResponse struct {
	Templates []templateSummary `json:"templates"`
}

type templateResponse struct {
	Slug     string                  `json:"slug"`
	Name     string                  `json:"name"`
	Kind     models.TemplateKind     `json:"kind"`
	Format   models.TemplateFormat   `json:"format"`
	Draft    *models.TemplateVersion `json:"draft"`
	Approved *models.TemplateVersion `json:"approved"`
}

type variablesResponse struct {
	BuiltIn    []string `json:"built_in"`
	Attributes []string `json:"attributes"`
}

type assetItem struct {
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Bytes    int64  `json:"bytes"`
}

type assetsResponse struct {
	Assets []assetItem `json:"assets"`
}

type savedResponse struct {
	Template   string             `json:"template"`
	Version    int                `json:"version"`
	Lint       []models.LintIssue `json:"lint"`
	PreviewURL string             `json:"preview_url"`
}

type previewResponse struct {
	Version int     `json:"version"`
	Subject string  `json:"subject"`
	HTML    string  `json:"html"`
	Text    *string `json:"text"`
}

type lintResponse struct {
	Issues []models.LintIssue `json:"issues"`
}

type uploadedAssetResponse struct {
	URL   string `json:"url"`
	Bytes int64  `json:"bytes"`
}

type previewURLResponse struct {
	URL string `json:"url"`
}

func addTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "list_workspaces", Description: "List the Sesame workspaces this token can reach."}, tool(listWorkspaces))
	mcp.AddTool(server, &mcp.Tool{Name: "list_templates", Description: "List a workspace's email templates with their draft and approved version numbers."}, tool(listTemplates))
	mcp.AddTool(server, &mcp.Tool{Name: "get_template", Description: "Get a template's current draft and its approved version: subject, HTML, text and lint."}, tool(getTemplate))
	mcp.AddTool(server, &mcp.Tool{Name: "list_variables", Description: "List the variables a template can use: contact attributes this workspace has, plus the built-in ones."}, tool(listVariables))
	mcp.AddTool(server, &mcp.Tool{Name: "list_assets", Description: "List the images uploaded for this workspace's templates, with the URLs to use in HTML."}, tool(listAssets))
	mcp.AddTool(server, &mcp.Tool{Name: "create_template", Description: "Create a template with its first draft version. A person approves it in Sesame before it can be sent."}, tool(createTemplate))
	mcp.AddTool(server, &mcp.Tool{Name: "update_template", Description: "Save new content as the template's next draft version. Earlier versions are kept."}, tool(updateTemplate))
	mcp.AddTool(server, &mcp.Tool{Name: "render_preview", Description: "Render the template's draft for the sample contact, or for one contact by email address."}, tool(renderPreview))
	mcp.AddTool(server, &mcp.Tool{Name: "lint_template", Description: "Check a template for problems: errors block approval, warnings are worth fixing."}, tool(lintTemplate))
	mcp.AddTool(server, &mcp.Tool{Name: "upload_asset", Description: "Upload an image for templates and get the public URL to put in an <img> tag."}, tool(uploadAsset))
	mcp.AddTool(server, &mcp.Tool{Name: "draft_automation", Description: "Draft an automation: emails that go to one person at a time once something happens. A person turns it on in Sesame. to_fix says what is still missing."}, tool(draftAutomation))
	mcp.AddTool(server, &mcp.Tool{Name: "get_preview_url", Description: "Get the link to the template's page in Sesame, where a person sees the live preview and approves it."}, tool(getPreviewURL))
}

func listWorkspaces(ctx context.Context, token *models.PersonalAccessToken, _ struct{}) (any, error) {
	_, query, err := reachable(ctx, token)
	if err != nil {
		return nil, err
	}
	workspaces, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]workspaceItem, 0, len(workspaces))
	for _, workspace := range workspaces {
		list = append(list, workspaceItem{Slug: workspace.Slug, Name: workspace.Name})
	}

	return workspacesResponse{Workspaces: list}, models.RecordMcpCall(ctx, token, nil, "list_workspaces", fmt.Sprintf("%d workspaces", len(list)))
}

func listTemplates(ctx context.Context, token *models.PersonalAccessToken, in inWorkspace) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	templates, err := models.TemplateListOf(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}
	list := make([]templateSummary, len(templates))
	for i, template := range templates {
		list[i] = templateSummary{
			Slug:            template.Slug,
			Name:            template.Name,
			Kind:            template.Kind,
			DraftVersion:    template.DraftNumber,
			ApprovedVersion: template.ApprovedNumber,
		}
	}

	return templatesResponse{Templates: list}, models.RecordMcpCall(ctx, token, &workspace, "list_templates", fmt.Sprintf("%d templates", len(list)))
}

func getTemplate(ctx context.Context, token *models.PersonalAccessToken, in templateRef) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	template, err := find(ctx, &workspace, in.Template)
	if err != nil {
		return nil, err
	}
	draft, approved, err := versions(ctx, &template)
	if err != nil {
		return nil, err
	}

	return templateResponse{
		Slug:     template.Slug,
		Name:     template.Name,
		Format:   template.Format,
		Kind:     template.Kind,
		Draft:    draft,
		Approved: approved,
	}, models.RecordMcpCall(ctx, token, &workspace, "get_template", template.Slug)
}

func listVariables(ctx context.Context, token *models.PersonalAccessToken, in inWorkspace) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	attributes, err := actions.AttributeKeys(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}
	if attributes == nil {
		attributes = []string{}
	}

	return variablesResponse{BuiltIn: actions.BuiltIn, Attributes: attributes},
		models.RecordMcpCall(ctx, token, &workspace, "list_variables", fmt.Sprintf("%d attributes", len(attributes)))
}

func listAssets(ctx context.Context, token *models.PersonalAccessToken, in inWorkspace) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	stored, err := actions.TemplateAssetsOf(ctx, &workspace)
	if err != nil {
		return nil, err
	}
	assets := make([]assetItem, len(stored))
	for i, asset := range stored {
		assets[i] = assetItem{Filename: asset.Filename, URL: asset.URL, Bytes: asset.Bytes}
	}

	return assetsResponse{Assets: assets}, models.RecordMcpCall(ctx, token, &workspace, "list_assets", fmt.Sprintf("%d images", len(assets)))
}

func createTemplate(ctx context.Context, token *models.PersonalAccessToken, in newTemplate) (any, error) {
	if in.Kind != models.TemplateMarketing && in.Kind != models.TemplateTransactional {
		return nil, refusal(`kind is "marketing" or "transactional".`)
	}
	if err := in.fits(in.format()); err != nil {
		return nil, err
	}
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	template, version, err := actions.CreateTemplate(ctx, &workspace, actions.Author{Token: token}, actions.NewTemplate{
		Name:   in.Name,
		Kind:   in.Kind,
		Format: in.format(),
		Draft:  in.draft(),
	})
	if err != nil {
		return nil, err
	}
	if err := models.RecordMcpCall(ctx, token, &workspace, "create_template", template.Slug+" → v1"); err != nil {
		return nil, err
	}

	return saved(ctx, &workspace, &template, &version)
}

func updateTemplate(ctx context.Context, token *models.PersonalAccessToken, in edit) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	template, err := find(ctx, &workspace, in.Template)
	if err != nil {
		return nil, err
	}
	if err := in.fits(template.Format); err != nil {
		return nil, err
	}
	version, err := actions.SaveVersion(ctx, &template, in.draft(), actions.Author{Token: token})
	if err != nil {
		return nil, err
	}
	if err := models.RecordMcpCall(ctx, token, &workspace, "update_template", fmt.Sprintf("%s → v%d", template.Slug, version.Number)); err != nil {
		return nil, err
	}

	return saved(ctx, &workspace, &template, &version)
}

func renderPreview(ctx context.Context, token *models.PersonalAccessToken, in preview) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	template, draft, err := withDraft(ctx, &workspace, in.Template)
	if err != nil {
		return nil, err
	}
	vars, err := previewVars(ctx, &workspace, in.Contact)
	if err != nil {
		return nil, err
	}
	rendered, err := actions.RenderVersion(&draft, vars)
	if err != nil {
		return nil, refusal(fmt.Sprintf("v%d doesn't render. %v", draft.Number, err))
	}
	if err := models.RecordMcpCall(ctx, token, &workspace, "render_preview", fmt.Sprintf("%s v%d", template.Slug, draft.Number)); err != nil {
		return nil, err
	}

	return previewResponse{Version: draft.Number, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text}, nil
}

// previewVars is the named contact's variables, or the sample contact's when none is named.
func previewVars(ctx context.Context, workspace *models.Workspace, email string) (map[string]any, error) {
	if email == "" {
		return actions.SampleVars(ctx, workspace)
	}
	contact, err := model.Related[models.Contact](workspace, "contacts").WhereEq("email", strings.ToLower(email)).First(ctx)
	if db.IsNotFound(err) {
		return nil, refusal("No contact has the address " + email + ".")
	} else if err != nil {
		return nil, err
	}

	return actions.ContactVars(contact.Email, contact.Name, contact.Attributes.V, "#", "#"), nil
}

func lintTemplate(ctx context.Context, token *models.PersonalAccessToken, in lintRequest) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	var issues []models.LintIssue
	if in.Subject != nil && in.HTML != nil {
		template, err := find(ctx, &workspace, in.Template)
		if err != nil {
			return nil, err
		}
		if issues, err = actions.Lint(ctx, &template, *in.Subject, *in.HTML, in.Text); err != nil {
			return nil, err
		}
	} else {
		_, draft, err := withDraft(ctx, &workspace, in.Template)
		if err != nil {
			return nil, err
		}
		issues = draft.Lint.V
	}
	summary := fmt.Sprintf("%d issues", len(issues))
	switch len(issues) {
	case 0:
		summary = "no issues"
	case 1:
		summary = "1 issue"
	}
	if issues == nil {
		issues = []models.LintIssue{}
	}

	return lintResponse{Issues: issues}, models.RecordMcpCall(ctx, token, &workspace, "lint_template", summary)
}

func uploadAsset(ctx context.Context, token *models.PersonalAccessToken, in upload) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	content, err := decodeBase64(in.Data[strings.LastIndex(in.Data, ",")+1:])
	if err != nil {
		return nil, refusal("data isn't valid base64.")
	}
	if len(content) > actions.MaxTemplateAssetBytes {
		return nil, refusal("Images can be up to 5 MB.")
	}
	contentType := http.DetectContentType(content)
	if !actions.AllowedTemplateAssetMIME(contentType) {
		return nil, refusal("Upload a PNG, JPEG, GIF or WebP image.")
	}
	asset, err := actions.StoreAsset(ctx, &workspace, in.Filename, contentType, content, token.UserID)
	if err != nil {
		return nil, err
	}
	url, err := storage.Use(models.TemplateAssetDisk).URL(ctx, asset.Path)
	if err != nil {
		return nil, err
	}

	return uploadedAssetResponse{URL: url, Bytes: asset.Bytes}, models.RecordMcpCall(ctx, token, &workspace, "upload_asset", asset.Filename)
}

func getPreviewURL(ctx context.Context, token *models.PersonalAccessToken, in templateRef) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	template, err := find(ctx, &workspace, in.Template)
	if err != nil {
		return nil, err
	}
	url, err := previewURL(ctx, &workspace, &template)
	if err != nil {
		return nil, err
	}

	return previewURLResponse{URL: url}, models.RecordMcpCall(ctx, token, &workspace, "get_preview_url", template.Slug)
}
