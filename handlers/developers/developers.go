// Package developers shows API keys, direct sending and AI apps on one page.
package developers

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/access"
	"app/aws/iam"
	"app/events"
	"app/mcp"
	"app/models"
	"app/onboarding"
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
	usage, err := models.ApiKeyUsageSummary(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	summaries := make([]models.ApiKeySummary, len(keys))
	for i, key := range keys {
		u := usage[key.ID]
		summaries[i] = models.ApiKeySummary{ApiKey: key, Requests30d: u.Requests30d, Errors30d: u.Errors30d}
	}
	sendCredentials, err := model.Related[models.SendCredential](&workspace, "send_credentials").
		WhereNull("revoked_at").Latest("created_at").Get(r)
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
	endpoints, err := model.Related[models.WebhookEndpoint](&workspace, "webhook_endpoints").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManageAws, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	sendPermissionsOutdated := connection != nil && connection.Lacks(iam.SendCredentialsSince)
	var updatePermissionsURL *string
	if sendPermissionsOutdated && canManageAws {
		if updatePermissionsURL, err = onboarding.UpdatePermissionsURL(r, connection); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("developers/Show", inertia.Props{
		"keys": summaries,
		"api_failures": inertia.Lazy(func(ctx context.Context) ([]models.ApiKeyFailureRow, error) {
			return models.RecentApiKeyFailures(ctx, workspace.ID, 100)
		}),
		"send_credentials":          sendCredentials,
		"regions":                   regions,
		"connections":               connections,
		"mailgun_url":               urls.To(r, "/v3"),
		"ai":                        ai,
		"webhooks":                  endpoints,
		"types":                     events.Types,
		"can_manage_aws":            canManageAws,
		"send_permissions_outdated": sendPermissionsOutdated,
		"update_permissions_url":    updatePermissionsURL,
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
			SMTPHost:         smtpHost(region.Region),
			ConfigurationSet: region.ConfigSet,
		})
	}

	return regions, err
}

func smtpHost(region string) string {
	return "email-smtp." + region + ".amazonaws.com"
}
