// Package developers shows API keys, direct sending, webhooks and AI apps on one page.
package developers

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/aiconnections"
	"app/mcp"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	keys, err := model.Related[models.ApiKey](&workspace, "api_keys").WhereNull("revoked_at").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions, err := directSending(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	webhooks, err := models.HealthOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	connections, err := aiconnections.Connections(r, &workspace, user)
	if err != nil {
		return web.Fail(err)
	}
	tokens, err := model.Related[models.PersonalAccessToken](user, "personal_access_tokens").WhereNull("revoked_at").WhereNull("oauth_client_id").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ai, err := mcp.Panel(r, user, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canEditTemplates, err := auth.Can(r, models.EditTemplates(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("developers/Show", inertia.Props{
		"keys":               keys,
		"regions":            regions,
		"webhooks":           webhooks,
		"connections":        connections,
		"tokens":             tokens,
		"ai":                 ai,
		"can_edit_templates": canEditTemplates,
		"can_manage":         canManage,
	})
}

// directSending lists the SMTP hosts and configuration sets for sending straight through SES, which only an own AWS
// account has.
func directSending(ctx context.Context, workspace *models.Workspace) ([]map[string]any, error) {
	regions := []map[string]any{}
	if workspace.Mode != models.Byo {
		return regions, nil
	}

	active, err := model.Related[models.WorkspaceRegion](workspace, "regions").
		WhereEq("status", models.WorkspaceRegionActive).
		OrderBy("region").
		Get(ctx)
	for _, region := range active {
		regions = append(regions, map[string]any{
			"region":            region.Region,
			"smtp_host":         "email-smtp." + region.Region + ".amazonaws.com",
			"configuration_set": region.ConfigSet,
		})
	}

	return regions, err
}
