package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/services/aws"
	"app/tests"
	"app/workflows"
)

// serving is the serving connection, with an existing tenant in eu-west-1.
func serving(client *laraveltest.Client) {
	existing := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	tests.TenantRegion(client, &existing, "eu-west-1")
}

func workspaceNow(client *laraveltest.Client, workspace models.Workspace) models.Workspace {
	return must(model.Find[models.Workspace](client.Context(), workspace.ID))
}

func regionNow(client *laraveltest.Client, region models.WorkspaceRegion) models.WorkspaceRegion {
	return must(model.Find[models.WorkspaceRegion](client.Context(), region.ID))
}

// activeTenant is a tenant out of the sandbox, with its SES tenant in eu-west-1.
func activeTenant(client *laraveltest.Client) (models.Workspace, models.WorkspaceRegion) {
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	check(model.Update(client.Context(), &workspace, db.Values{"sending_status": models.Active}))

	return workspace, tests.TenantRegion(client, &workspace, "eu-west-1")
}

func sesTenant(client *laraveltest.Client, region models.WorkspaceRegion) aws.TenantSending {
	status, _ := tests.FakeAWS(client).TenantSending(region.Region, *region.SesTenantName)

	return status.Customer
}

var globex = map[string]any{"name": "Globex", "region": "eu-west-1", "owner_email": "Owner@Globex.com"}

func TestOwnersCreateATenantInTheSandboxAndInviteItsOwner(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	started := workflowtest.New(client)
	emails := mailtest.New(client)
	serving(client)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).PostJSON("/admin/tenants", globex).AssertRedirect("/admin/tenants")

	workspace := must(model.Query[models.Workspace]().WhereEq("name", "Globex").First(ctx))
	if workspace.Mode != models.Tenant || workspace.SendingStatus != models.Sandbox || workspace.HomeRegion != "eu-west-1" {
		t.Errorf("workspace = %s %s %s", workspace.Mode, workspace.SendingStatus, workspace.HomeRegion)
	}
	region := must(model.Related[models.WorkspaceRegion](&workspace, "regions").First(ctx))
	if region.Status != models.WorkspaceRegionProvisioning || *region.DailyQuota != 200 {
		t.Errorf("region = %s %d", region.Status, *region.DailyQuota)
	}
	started.AssertStarted(func(w workflows.ProvisionWorkspaceRegion) bool { return w.WorkspaceRegionID == region.ID })

	owner := must(model.Query[models.User]().WhereEq("email", "owner@globex.com").First(ctx))
	client.AssertDatabaseHas("memberships", db.Values{"user_id": owner.ID, "role": models.Owner, "status": models.MembershipInvited})
	emails.AssertQueuedTimes[mails.Invitation](1)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "tenant.created", "actor_type": models.ActorPlatformAdmin, "workspace_id": workspace.ID})

	client.ActingAs(&admin).Get("/admin/tenants").
		AssertInertia("admin/tenants/Index").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("tenants", 2).Etc() }).
		AssertProp("regions", []string{"eu-west-1"})
}

func TestTenantsNeedAServingAccount(t *testing.T) {
	client := tests.New(t)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).PostJSON("/admin/tenants", globex).AssertInvalid("region")

	client.AssertDatabaseEmpty("workspace_regions")
}

func TestTenantsOnlyGoToRegionsTheAccountServes(t *testing.T) {
	client := tests.New(t)
	serving(client)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).
		PostJSON("/admin/tenants", map[string]any{"name": "Globex", "region": "ap-south-1", "owner_email": "owner@globex.com"}).
		AssertInvalid("region")
}

func TestSupportStaffCannotCreateTenants(t *testing.T) {
	client := tests.New(t)
	serving(client)
	support := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformSupport)))

	support.Get("/admin/tenants").AssertProp("can_operate", false)
	support.PostJSON("/admin/tenants", globex).AssertForbidden()
}

func TestSupportPausesAndResumesATenantAndItsSESTenant(t *testing.T) {
	client := tests.New(t)
	workspace, region := activeTenant(client)
	support := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformSupport)))
	page := "/admin/tenants/" + workspace.Slug

	support.Get(page).
		AssertInertia("admin/tenants/Show").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("regions", 1).Etc() }).
		AssertProp("can_operate", false)

	support.PostJSON(page+"/pause", map[string]any{"note": "Bounces are climbing; looking into it."}).AssertRedirect(page)

	paused := workspaceNow(client, workspace)
	if paused.SendingStatus != models.Paused || *paused.StatusNote != "Bounces are climbing; looking into it." {
		t.Errorf("paused = %s %v", paused.SendingStatus, paused.StatusNote)
	}
	if status := sesTenant(client, region); status != aws.SendingDisabled {
		t.Errorf("SES tenant = %s", status)
	}

	support.Delete(page + "/pause").AssertRedirect(page)

	resumed := workspaceNow(client, workspace)
	if resumed.SendingStatus != models.Active || resumed.StatusNote != nil {
		t.Errorf("resumed = %s %v", resumed.SendingStatus, resumed.StatusNote)
	}
	if status := sesTenant(client, region); status != aws.SendingReinstated {
		t.Errorf("SES tenant = %s", status)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "tenant.status_changed", "actor_type": models.ActorPlatformAdmin, "workspace_id": workspace.ID})
}

func TestOnlyOwnersSuspendAndChangeQuotas(t *testing.T) {
	client := tests.New(t)
	workspace, region := activeTenant(client)
	support := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformSupport)))
	owner := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformOwner)))
	page := "/admin/tenants/" + workspace.Slug
	suspension, quota := map[string]any{"note": "Spam reports"}, map[string]any{"region": "eu-west-1", "quota": 5000}

	support.PostJSON(page+"/suspension", suspension).AssertForbidden()
	support.PostJSON(page+"/quotas", quota).AssertForbidden()

	owner.PostJSON(page+"/suspension", suspension).AssertRedirect(page)
	if status := workspaceNow(client, workspace).SendingStatus; status != models.Suspended {
		t.Errorf("status = %s", status)
	}
	owner.PostJSON(page+"/quotas", quota).AssertRedirect(page)
	if dailyQuota := regionNow(client, region).DailyQuota; *dailyQuota != 5000 {
		t.Errorf("quota = %d", *dailyQuota)
	}
}

func TestAQuotaChangeTakesATenantOutOfTheSandbox(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	tests.TenantRegion(client, &workspace, "eu-west-1")
	owner := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformOwner)))
	quotas := "/admin/tenants/" + workspace.Slug + "/quotas"

	owner.PostJSON(quotas, map[string]any{"region": "eu-west-1", "quota": 60_000}).AssertInvalid("quota")
	owner.PostJSON(quotas, map[string]any{"region": "eu-west-1", "quota": 2000}).AssertRedirect("/admin/tenants/" + workspace.Slug)

	if status := workspaceNow(client, workspace).SendingStatus; status != models.Active {
		t.Errorf("status = %s", status)
	}
}

func readyConnection(client *laraveltest.Client) models.AwsConnection {
	return client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
		c.Status = models.ConnectionReady
		c.AccountID = new("123456789012")
	})
}

func TestOwnersTurnOnTenantServingByAcceptingTheStatement(t *testing.T) {
	client := tests.New(t)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)
	connection := readyConnection(client)

	client.ActingAs(&admin).
		PostJSON("/admin/operator-acceptances", map[string]any{"aws_connection_id": connection.ID, "accepted": true}).
		AssertRedirect("/admin/platform-connection")

	if connection = must(model.Find[models.AwsConnection](client.Context(), connection.ID)); !connection.ServesTenants {
		t.Error("the connection doesn't serve tenants")
	}
	client.AssertDatabaseHas("operator_acceptances", db.Values{"user_id": admin.ID, "aws_connection_id": connection.ID, "statement_version": models.OperatorStatementVersion})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "tenants.serving_enabled", "actor_type": models.ActorPlatformAdmin, "actor_id": admin.ID})
}

func TestServingNeedsTheStatementAccepted(t *testing.T) {
	client := tests.New(t)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)
	connection := readyConnection(client)

	client.ActingAs(&admin).
		PostJSON("/admin/operator-acceptances", map[string]any{"aws_connection_id": connection.ID, "accepted": false}).
		AssertInvalid("accepted")

	client.AssertDatabaseMissing("aws_connections", db.Values{"serves_tenants": true})
}

func TestOnlyOneAccountServesTenants(t *testing.T) {
	client := tests.New(t)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)
	client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
		c.Status = models.ConnectionReady
		c.ServesTenants = true
	})
	other := readyConnection(client)

	client.ActingAs(&admin).
		PostJSON("/admin/operator-acceptances", map[string]any{"aws_connection_id": other.ID, "accepted": true}).
		AssertInvalid("aws_connection_id")
}

func TestSupportStaffCanLookButNotTurnServingOn(t *testing.T) {
	client := tests.New(t)
	support := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformSupport)))
	connection := readyConnection(client)

	support.Get("/admin/platform-connection").
		AssertInertia("admin/PlatformConnection").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("connections", 1).Etc() }).
		AssertProp("can_operate", false)
	support.PostJSON("/admin/operator-acceptances", map[string]any{"aws_connection_id": connection.ID, "accepted": true}).
		AssertForbidden()

	member := client.Create(factories.User)
	client.ActingAs(&member).Get("/admin/platform-connection").AssertNotFound()
}

const tenantUseCase = "Password resets and receipts for our customers, sent only to people who signed up."

func TestAnOwnerOpensATenantAndEveryChangeIsTheirs(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	tests.TenantRegion(client, &workspace, "eu-west-1")
	owner := tests.PlatformAdmin(client, models.PlatformOwner)
	opened := client.ActingAs(&owner).WithSession(map[string]any{models.ImpersonationSessionKey: workspace.ID})
	dashboard := "/w/" + workspace.Slug

	client.ActingAs(&owner).Post("/admin/tenants/"+workspace.Slug+"/impersonation", nil).
		AssertRedirect(dashboard).
		AssertSessionHas(models.ImpersonationSessionKey, workspace.ID)

	opened.Get(dashboard).
		AssertProp("workspace.role", "admin").
		AssertProp("workspace.impersonating", true)
	opened.PostJSON(dashboard+"/limit-requests", map[string]any{"region": "eu-west-1", "requested_quota": 1000, "use_case": tenantUseCase}).
		AssertRedirect(dashboard + "/sending-limits")

	client.AssertDatabaseHas("audit_logs", db.Values{"action": "limit_request.created", "actor_type": models.ActorPlatformAdmin, "actor_id": owner.ID})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "impersonation.write", "actor_id": owner.ID, "workspace_id": workspace.ID})

	opened.Delete("/admin/impersonation").
		AssertRedirect("/admin/tenants/" + workspace.Slug).
		AssertSessionMissing(models.ImpersonationSessionKey)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "impersonation.ended", "actor_id": owner.ID, "workspace_id": workspace.ID})
}

func TestSupportStaffCanOnlyLook(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	tests.TenantRegion(client, &workspace, "eu-west-1")
	support := tests.PlatformAdmin(client, models.PlatformSupport)
	opened := client.ActingAs(&support).WithSession(map[string]any{models.ImpersonationSessionKey: workspace.ID})

	opened.Get("/w/"+workspace.Slug).AssertProp("workspace.role", "viewer")
	opened.PostJSON("/w/"+workspace.Slug+"/limit-requests", map[string]any{"region": "eu-west-1", "requested_quota": 1000, "use_case": tenantUseCase}).
		AssertForbidden()
}

func TestOnlyPlatformStaffGetInAndOnlyToTenants(t *testing.T) {
	client := tests.New(t)
	tenant := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	byo := client.Create(factories.Workspace)
	owner := tests.PlatformAdmin(client, models.PlatformOwner)
	stranger := client.Create(factories.User)

	client.ActingAs(&stranger).WithSession(map[string]any{models.ImpersonationSessionKey: tenant.ID}).
		Get("/w/" + tenant.Slug).
		AssertNotFound()
	client.ActingAs(&owner).Post("/admin/tenants/"+byo.Slug+"/impersonation", nil).AssertNotFound()
}
