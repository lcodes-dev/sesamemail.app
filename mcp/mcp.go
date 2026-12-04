// Package mcp serves Sesame's template tools to AI harnesses over the Model Context Protocol.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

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

func addTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "list_workspaces", Description: "List the Sesame workspaces this token can reach."}, tool(listWorkspaces))
	mcp.AddTool(server, &mcp.Tool{Name: "list_templates", Description: "List a workspace's email templates with their draft and approved version numbers."}, tool(listTemplates))
	mcp.AddTool(server, &mcp.Tool{Name: "get_template", Description: "Get a template's current draft and its approved version: subject, HTML, text and lint."}, tool(getTemplate))
	mcp.AddTool(server, &mcp.Tool{Name: "list_variables", Description: "List the variables a template can use: contact attributes this workspace has, plus the built-in ones."}, tool(listVariables))
	mcp.AddTool(server, &mcp.Tool{Name: "list_assets", Description: "List the images uploaded for this workspace's templates, with the URLs to use in HTML."}, tool(listAssets))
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
	template, err := model.Related[models.Template](&workspace, "templates").WhereEq("slug", in.Template).First(ctx)
	if db.IsNotFound(err) {
		return nil, refusal(fmt.Sprintf("There's no template %q. list_templates shows the slugs.", in.Template))
	} else if err != nil {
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
