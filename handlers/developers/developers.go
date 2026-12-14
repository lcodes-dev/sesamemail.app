// Package developers shows API keys, direct sending and AI apps on one page.
package developers

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/mcp"
	"app/models"
)

type directRegion struct {
	Region           string  `json:"region"`
	SMTPHost         string  `json:"smtp_host"`
	ConfigurationSet *string `json:"configuration_set"`
}

func Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	user := models.CurrentUser(r)
	keys, err := model.Related[models.ApiKey](&workspace, "api_keys").WhereNull("revoked_at").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions, err := directSending(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	connections, err := models.AIConnectionsOf(r, &workspace, user)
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
		"connections":        connections,
		"ai":                 ai,
		"can_edit_templates": canEditTemplates,
		"can_manage":         canManage,
	})
}

// directSending lists the SMTP hosts and configuration sets for sending straight through SES.
func directSending(ctx context.Context, workspace *models.Workspace) ([]directRegion, error) {
	regions := []directRegion{}
	active, err := workspace.Regions().
		WhereEq("wiring_status", models.WiringReady).
		OrderBy("region").
		Get(ctx)
	for _, region := range active {
		regions = append(regions, directRegion{
			Region:           region.Region,
			SMTPHost:         "email-smtp." + region.Region + ".amazonaws.com",
			ConfigurationSet: region.ConfigSet,
		})
	}

	return regions, err
}
