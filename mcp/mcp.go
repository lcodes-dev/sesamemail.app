// Package mcp serves Sesame's template tools to AI harnesses over the Model Context Protocol.
package mcp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/urls"

	"uuid"

	"app/actions"
	"app/models"
)

const instructions = "Create and edit Sesame email templates. Saving makes a new draft version; a person approves it in Sesame before any campaign can send it."

// Handler is stateless: every request carries its token, so any server process can answer it.
func Handler() http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "sesame", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: instructions})
	addTools(server)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless: true,
		// A tunnel or proxy on the same machine forwards the public host to a loopback address; the bearer token is
		// what keeps a rebinding page out.
		DisableLocalhostProtection: true,
		JSONResponse:               true,
		MaxRequestBodyBytes:        12 << 20,
	})
}

// refusal is what the AI sees when a call can't go through: a reason it can act on.
type refusal string

func (r refusal) Error() string { return string(r) }

// tool adapts fn to the SDK, handing it the caller's token and hiding internal errors from the AI.
func tool[In any](fn func(context.Context, *models.PersonalAccessToken, In) (any, error)) mcp.ToolHandlerFor[In, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := fn(ctx, auth.User[models.PersonalAccessToken](ctx), in)
		var reason refusal
		if err != nil && !errors.As(err, &reason) {
			slog.ErrorContext(ctx, "MCP tool failed", "error", err)
			err = refusal("Something went wrong on Sesame's side. Try again in a moment.")
		}

		return nil, out, err
	}
}

type inWorkspace struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace."`
}

type templateRef struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace."`
	Template  string `json:"template" jsonschema:"The template's slug, from list_templates."`
}

type content struct {
	Subject string  `json:"subject" jsonschema:"The subject line. Jinja, like the body: {{ first_name }}."`
	HTML    string  `json:"html" jsonschema:"The HTML body. Marketing emails need an {{ unsubscribe_url }} link."`
	Text    *string `json:"text,omitempty" jsonschema:"An optional plain-text body."`
	Note    *string `json:"note,omitempty" jsonschema:"What was asked for, in a sentence. People see it next to the version in Sesame."`
}

func (c content) draft() actions.Draft {
	draft := actions.Draft{Subject: c.Subject, HTML: c.HTML, Note: c.Note}
	if c.Text != nil && strings.TrimSpace(*c.Text) != "" {
		draft.Text = c.Text
	}

	return draft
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

// maxImageBytes matches the limit on images uploaded in Sesame.
const maxImageBytes = 5 << 20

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
	mcp.AddTool(server, &mcp.Tool{Name: "get_preview_url", Description: "Get the link to the template's page in Sesame, where a person sees the live preview and approves it."}, tool(getPreviewURL))
}

func listWorkspaces(ctx context.Context, token *models.PersonalAccessToken, _ struct{}) (any, error) {
	query, err := reachable(ctx, token)
	if err != nil {
		return nil, err
	}
	workspaces, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]map[string]any, 0, len(workspaces))
	for _, workspace := range workspaces {
		list = append(list, map[string]any{"slug": workspace.Slug, "name": workspace.Name})
	}

	return map[string]any{"workspaces": list}, models.RecordMcpCall(ctx, token, nil, "list_workspaces", fmt.Sprintf("%d workspaces", len(list)))
}

func listTemplates(ctx context.Context, token *models.PersonalAccessToken, in inWorkspace) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	templates, err := model.Related[models.Template](&workspace, "templates").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]map[string]any, 0, len(templates))
	for i := range templates {
		draft, approved, err := versions(ctx, &templates[i])
		if err != nil {
			return nil, err
		}
		list = append(list, map[string]any{
			"slug":             templates[i].Slug,
			"name":             templates[i].Name,
			"kind":             templates[i].Kind,
			"draft_version":    number(draft),
			"approved_version": number(approved),
		})
	}

	return map[string]any{"templates": list}, models.RecordMcpCall(ctx, token, &workspace, "list_templates", fmt.Sprintf("%d templates", len(list)))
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

	return map[string]any{
		"slug":     template.Slug,
		"name":     template.Name,
		"kind":     template.Kind,
		"draft":    draft,
		"approved": approved,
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

	return map[string]any{"built_in": actions.BuiltIn, "attributes": attributes},
		models.RecordMcpCall(ctx, token, &workspace, "list_variables", fmt.Sprintf("%d attributes", len(attributes)))
}

func listAssets(ctx context.Context, token *models.PersonalAccessToken, in inWorkspace) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	stored, err := model.Related[models.TemplateAsset](&workspace, "template_assets").Latest("created_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	assets := make([]map[string]any, 0, len(stored))
	for _, asset := range stored {
		url, err := storage.Use(models.TemplateAssetDisk).URL(ctx, asset.Path)
		if err != nil {
			return nil, err
		}
		assets = append(assets, map[string]any{"filename": asset.Filename, "url": url, "bytes": asset.Bytes})
	}

	return map[string]any{"assets": assets}, models.RecordMcpCall(ctx, token, &workspace, "list_assets", fmt.Sprintf("%d images", len(assets)))
}

func createTemplate(ctx context.Context, token *models.PersonalAccessToken, in newTemplate) (any, error) {
	if in.Kind != models.TemplateMarketing && in.Kind != models.TemplateTransactional {
		return nil, refusal(`kind is "marketing" or "transactional".`)
	}
	workspace, err := editable(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	slug, err := actions.UniqueTemplateSlug(ctx, &workspace, in.Name)
	if err != nil {
		return nil, err
	}
	template := models.Template{WorkspaceID: workspace.ID, Name: in.Name, Slug: slug, Kind: in.Kind}
	if err := model.Create(ctx, &template); err != nil {
		return nil, err
	}
	version, err := actions.SaveVersion(ctx, &template, in.draft(), actions.Author{Token: token})
	if err != nil {
		return nil, err
	}
	if err := models.RecordMcpCall(ctx, token, &workspace, "create_template", template.Slug+" → v1"); err != nil {
		return nil, err
	}

	return saved(ctx, &workspace, &template, &version)
}

func updateTemplate(ctx context.Context, token *models.PersonalAccessToken, in edit) (any, error) {
	workspace, err := editable(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	template, err := find(ctx, &workspace, in.Template)
	if err != nil {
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

	return map[string]any{"version": draft.Number, "subject": rendered.Subject, "html": rendered.HTML, "text": rendered.Text}, nil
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

	return map[string]any{"issues": issues}, models.RecordMcpCall(ctx, token, &workspace, "lint_template", summary)
}

func uploadAsset(ctx context.Context, token *models.PersonalAccessToken, in upload) (any, error) {
	workspace, err := editable(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	content, err := decodeBase64(in.Data[strings.LastIndex(in.Data, ",")+1:])
	if err != nil {
		return nil, refusal("data isn't valid base64.")
	}
	if len(content) > maxImageBytes {
		return nil, refusal("Images can be up to 5 MB.")
	}
	contentType := http.DetectContentType(content)
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, contentType) {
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

	return map[string]any{"url": url, "bytes": asset.Bytes}, models.RecordMcpCall(ctx, token, &workspace, "upload_asset", asset.Filename)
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

	return map[string]any{"url": url}, models.RecordMcpCall(ctx, token, &workspace, "get_preview_url", template.Slug)
}

// reachable is the workspaces the token reaches that its owner still belongs to.
func reachable(ctx context.Context, token *models.PersonalAccessToken) (*model.Builder[models.Workspace], error) {
	owner, err := model.Find[models.User](ctx, token.UserID)
	if err != nil {
		return nil, err
	}
	query := models.WorkspacesOf(&owner)
	if token.WorkspaceID != nil {
		query = query.WhereEq("workspaces.id", *token.WorkspaceID)
	}

	return query, nil
}

// workspaceFor is the workspace a call is about: the one named, among those the token reaches.
func workspaceFor(ctx context.Context, token *models.PersonalAccessToken, slug string) (models.Workspace, error) {
	query, err := reachable(ctx, token)
	if err != nil {
		return models.Workspace{}, err
	}
	switch {
	case slug != "":
		query = query.WhereEq("slug", slug)
	case token.WorkspaceID == nil:
		return models.Workspace{}, refusal("Name a workspace: list_workspaces shows the ones you can reach.")
	}
	workspace, err := query.First(ctx)
	if db.IsNotFound(err) {
		return workspace, refusal("That workspace doesn't exist or this token can't reach it.")
	}

	return workspace, err
}

// editable is a workspace the token may change templates in: it can write, and its owner may edit marketing there.
func editable(ctx context.Context, token *models.PersonalAccessToken, slug string) (models.Workspace, error) {
	if !token.Can(models.TemplatesWrite) {
		return models.Workspace{}, refusal("This token can only read templates.")
	}
	workspace, err := workspaceFor(ctx, token, slug)
	if err != nil {
		return workspace, err
	}
	owner, err := model.Find[models.User](ctx, token.UserID)
	if err != nil {
		return workspace, err
	}
	if err := models.EditMarketing(&workspace)(ctx, &owner); err != nil {
		return workspace, refusal("Your role in this workspace can't change templates.")
	}

	return workspace, nil
}

func find(ctx context.Context, workspace *models.Workspace, slug string) (models.Template, error) {
	template, err := model.Related[models.Template](workspace, "templates").WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return template, refusal(fmt.Sprintf("There's no template %q. list_templates shows the slugs.", slug))
	}

	return template, err
}

func withDraft(ctx context.Context, workspace *models.Workspace, slug string) (models.Template, models.TemplateVersion, error) {
	template, err := find(ctx, workspace, slug)
	if err != nil {
		return template, models.TemplateVersion{}, err
	}
	if template.DraftVersionID == nil {
		return template, models.TemplateVersion{}, refusal("This template has no version yet.")
	}
	draft, err := actions.CurrentDraft(ctx, &template)

	return template, draft, err
}

func saved(ctx context.Context, workspace *models.Workspace, template *models.Template, version *models.TemplateVersion) (any, error) {
	url, err := previewURL(ctx, workspace, template)

	return map[string]any{"template": template.Slug, "version": version.Number, "lint": version.Lint.V, "preview_url": url}, err
}

func previewURL(ctx context.Context, workspace *models.Workspace, template *models.Template) (string, error) {
	return urls.Route(ctx, "templates.show", "workspace", workspace.Slug, "template", template.ID.String())
}

// decodeBase64 takes the standard or URL-safe alphabet, padding optional.
func decodeBase64(text string) ([]byte, error) {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || r == '=':
			return -1
		case r == '-':
			return '+'
		case r == '_':
			return '/'
		}
		return r
	}, text)

	return base64.RawStdEncoding.DecodeString(text)
}

func versions(ctx context.Context, template *models.Template) (draft, approved *models.TemplateVersion, err error) {
	if draft, err = version(ctx, template.DraftVersionID); err != nil {
		return nil, nil, err
	}
	approved, err = version(ctx, template.ApprovedVersionID)

	return draft, approved, err
}

func version(ctx context.Context, id *uuid.UUID) (*models.TemplateVersion, error) {
	if id == nil {
		return nil, nil
	}
	found, err := model.Find[models.TemplateVersion](ctx, *id)

	return &found, err
}

func number(version *models.TemplateVersion) *int {
	if version == nil {
		return nil
	}

	return &version.Number
}
