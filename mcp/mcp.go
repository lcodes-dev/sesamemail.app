// Package mcp serves Sesame's template tools to AI harnesses over the Model Context Protocol.
package mcp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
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

// reachable is the token's owner and the workspaces the token reaches that they still belong to.
func reachable(ctx context.Context, token *models.PersonalAccessToken) (models.User, *model.Builder[models.Workspace], error) {
	owner, err := model.Find[models.User](ctx, token.UserID)
	if err != nil {
		return models.User{}, nil, err
	}

	return owner, models.WorkspacesOf(&owner).WhereEq("workspaces.id", token.WorkspaceID), nil
}

// workspaceFor is the workspace a call is about: the one named, among those the token reaches.
func workspaceFor(ctx context.Context, token *models.PersonalAccessToken, slug string) (models.Workspace, error) {
	workspace, _, err := workspaceAndOwner(ctx, token, slug)

	return workspace, err
}

func workspaceAndOwner(ctx context.Context, token *models.PersonalAccessToken, slug string) (models.Workspace, models.User, error) {
	owner, query, err := reachable(ctx, token)
	if err != nil {
		return models.Workspace{}, owner, err
	}
	if slug != "" {
		query = query.WhereEq("slug", slug)
	}
	workspace, err := query.First(ctx)
	if db.IsNotFound(err) {
		return workspace, owner, refusal("That workspace doesn't exist or this token can't reach it.")
	}

	return workspace, owner, err
}

// editable is a workspace the token may change templates in: its owner may edit marketing there.
func editable(ctx context.Context, token *models.PersonalAccessToken, slug string) (models.Workspace, error) {
	workspace, owner, err := workspaceAndOwner(ctx, token, slug)
	if err != nil {
		return workspace, err
	}
	if err := models.EditTemplates(&workspace)(ctx, &owner); err != nil {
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
	lint := version.Lint.V
	if lint == nil {
		lint = []models.LintIssue{}
	}

	return savedResponse{Template: template.Slug, Version: version.Number, Lint: lint, PreviewURL: url}, err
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
