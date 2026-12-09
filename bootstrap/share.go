package bootstrap

import (
	"context"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/billing"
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
	Slug                 string           `json:"slug"`
	Name                 string           `json:"name"`
	HomeRegion           string           `json:"home_region"`
	Role                 models.Role      `json:"role"`
	UnverifiedSenders    int              `json:"unverified_senders"`
	WaitingConversations int              `json:"waiting_conversations"`
	FailingWebhooks      int              `json:"failing_webhooks"`
	Locked               []models.Feature `json:"locked"`
}

type workspaceLink struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func share(r *web.Request) (inertia.Props, error) {
	user := models.CurrentUser(r)

	props := inertia.Props{
		"name":         config.From(r).App.Name,
		"status":       r.Session().Get("status"),
		"saas_enabled": services.From(r).Sesame.SaasEnabled,
		"user":         nil,
		"workspace":    nil,
		"workspaces":   []workspaceLink{},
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
	}

	return props, nil
}

func currentWorkspace(ctx context.Context, slug string, user *models.User) (*sharedWorkspace, error) {
	workspace, err := model.Query[models.Workspace]().WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	role, err := models.RoleOf(ctx, workspace.ID, user.ID)
	if err != nil || role == "" {
		return nil, err
	}

	unverified, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspace.ID).
		WhereNe("status", models.IdentityVerified).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	waiting, err := models.WaitingOn(ctx, &workspace, user)
	if err != nil {
		return nil, err
	}

	failing, err := models.FailingCount(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}

	locked, err := billing.Locked(ctx, &workspace)
	if err != nil {
		return nil, err
	}

	return &sharedWorkspace{
		Locked:               locked,
		WaitingConversations: waiting,
		Slug:                 workspace.Slug,
		Name:                 workspace.Name,
		HomeRegion:           workspace.HomeRegion,
		Role:                 role,
		UnverifiedSenders:    unverified,
		FailingWebhooks:      failing,
	}, nil
}

func workspacesOf(ctx context.Context, user *models.User) ([]workspaceLink, error) {
	workspaces, err := models.WorkspacesOf(user).Get(ctx)
	links := make([]workspaceLink, len(workspaces))
	for i, workspace := range workspaces {
		links[i] = workspaceLink{Slug: workspace.Slug, Name: workspace.Name}
	}

	return links, err
}
