package bootstrap

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/billing"
	"app/handlers/dashboard"
	"app/models"
	"app/services"
)

type sharedUser struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Email        string               `json:"email"`
	PlatformRole *models.PlatformRole `json:"platform_role"`
}

type sharedWorkspace struct {
	Slug                string           `json:"slug"`
	Name                string           `json:"name"`
	HomeRegion          string           `json:"home_region"`
	Role                models.Role      `json:"role"`
	UnverifiedSenders   int              `json:"unverified_senders"`
	UnreadConversations int              `json:"unread_conversations"`
	Locked              []models.Feature `json:"locked"`
}

type workspaceLink struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func share(r *web.Request) (inertia.Props, error) {
	user := models.CurrentUser(r)

	saasEnabled := services.From(r).Sesame.SaasEnabled
	var newsletter any = false
	if saasEnabled {
		newsletter = inertia.Lazy(func(ctx context.Context) (bool, error) {
			workspace, err := models.PlatformWorkspace(ctx)

			return workspace != nil, err
		})
	}

	props := inertia.Props{
		"name":          config.From(r).App.Name,
		"public_url":    strings.TrimRight(config.From(r).App.URL, "/"),
		"saas_enabled":  saasEnabled,
		"newsletter":    newsletter,
		"support_email": services.From(r).Sesame.SupportEmail,
		"user":          nil,
		"workspace":     nil,
		"workspaces":    []workspaceLink{},
	}
	if user == nil {
		return props, nil
	}

	props["user"] = sharedUser{ID: user.ID.String(), Name: user.Name, Email: user.Email, PlatformRole: user.PlatformRole}
	props["workspaces"] = inertia.Lazy(func(ctx context.Context) ([]workspaceLink, error) {
		return workspacesOf(ctx, user)
	})
	if slug := r.PathValue("workspace"); slug != "" {
		props["workspace"] = inertia.Lazy(func(ctx context.Context) (*sharedWorkspace, error) {
			return currentWorkspace(ctx, slug, user)
		})
		props["needs"] = inertia.Defer(func(ctx context.Context) (*dashboard.Needs, error) {
			workspace, _, err := memberOf(ctx, slug, user)
			if workspace == nil || err != nil {
				return nil, err
			}

			return dashboard.NeedsOf(ctx, workspace)
		})
	}

	return props, nil
}

func currentWorkspace(ctx context.Context, slug string, user *models.User) (*sharedWorkspace, error) {
	workspace, role, err := memberOf(ctx, slug, user)
	if workspace == nil || err != nil {
		return nil, err
	}

	unverified, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspace.ID).
		WhereNe("status", models.IdentityVerified).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	unread, err := models.UnreadIn(ctx, workspace)
	if err != nil {
		return nil, err
	}

	gate, err := billing.GateOf(ctx, workspace)
	if err != nil {
		return nil, err
	}

	return &sharedWorkspace{
		Locked:              gate.Locked(),
		UnreadConversations: unread,
		Slug:                workspace.Slug,
		Name:                workspace.Name,
		HomeRegion:          workspace.HomeRegion,
		Role:                role,
		UnverifiedSenders:   unverified,
	}, nil
}

// memberOf is the workspace at slug with the user's role in it, or nil when there's none or they aren't a member.
func memberOf(ctx context.Context, slug string, user *models.User) (*models.Workspace, models.Role, error) {
	workspace, ok := access.WorkspaceOf(ctx)
	if !ok {
		var err error
		workspace, err = model.Query[models.Workspace]().WhereEq("slug", slug).First(ctx)
		if db.IsNotFound(err) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
	}
	role, err := models.RoleOf(ctx, workspace.ID, user.ID)
	if err != nil || role == "" {
		return nil, "", err
	}

	return &workspace, role, nil
}

func workspacesOf(ctx context.Context, user *models.User) ([]workspaceLink, error) {
	workspaces, err := models.WorkspacesOf(user).Get(ctx)
	links := make([]workspaceLink, len(workspaces))
	for i, workspace := range workspaces {
		links[i] = workspaceLink{Slug: workspace.Slug, Name: workspace.Name}
	}

	return links, err
}
