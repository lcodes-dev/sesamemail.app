package feature_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/workflowtest"
	"uuid"

	"app/database/factories"
	"app/guardrails"
	"app/jobs"
	"app/models"
	"app/services/aws"
	"app/tests"
	"app/workflows"
)

// week records a workspace's last seven days of sends in usage_daily.
func week(client *laraveltest.Client, workspace *models.Workspace, sent, bounced, complained int) {
	for metric, count := range map[string]int{"sent": sent, "bounced": bounced, "complained": complained} {
		_, err := db.Exec(client.Context(), `insert into usage_daily (workspace_id, region, day, metric, count) values (?, 'eu-west-1', ?, ?, ?)`,
			workspace.ID, date.Of(date.Now(client.Context())), metric, count)
		check(err)
	}
}

func TestATenantOverTheBounceGuardrailIsPaused(t *testing.T) {
	client := tests.New(t)
	workspace, region := activeTenant(client)
	week(client, &workspace, 1000, 78, 0)

	check(guardrails.PauseUnhealthy(client.Context()))

	workspace = workspaceNow(client, workspace)
	if workspace.SendingStatus != models.Paused || !strings.HasPrefix(*workspace.StatusNote, "Auto-paused ") ||
		!strings.HasSuffix(*workspace.StatusNote, "bounce rate 7.8% exceeded the 5% guardrail") {
		t.Errorf("workspace = %s %q", workspace.SendingStatus, *workspace.StatusNote)
	}
	if status := sesTenant(client, region); status != aws.SendingDisabled {
		t.Errorf("SES tenant = %s", status)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "tenant.status_changed", "actor_type": models.ActorSystem, "workspace_id": workspace.ID})
}

func TestComplaintsPauseToo(t *testing.T) {
	client := tests.New(t)
	workspace, _ := activeTenant(client)
	week(client, &workspace, 1000, 0, 2)

	check(guardrails.PauseUnhealthy(client.Context()))

	if note := workspaceNow(client, workspace).StatusNote; !strings.HasSuffix(*note, "complaint rate 0.2% exceeded the 0.1% guardrail") {
		t.Errorf("note = %q", *note)
	}
}

func TestSmallSendersHealthySendersAndBYOAreLeftAlone(t *testing.T) {
	client := tests.New(t)
	small, _ := activeTenant(client)
	week(client, &small, 100, 50, 0)
	healthy, _ := activeTenant(client)
	week(client, &healthy, 1000, 10, 0)
	byo := client.Create(factories.Workspace)
	tests.SendingRegion(client, &byo, "eu-west-1")
	week(client, &byo, 1000, 100, 0)

	check(guardrails.PauseUnhealthy(client.Context()))

	for _, workspace := range []models.Workspace{small, healthy, byo} {
		if status := workspaceNow(client, workspace).SendingStatus; status != models.Active {
			t.Errorf("%s = %s", workspace.Name, status)
		}
	}
}

func TestAWSPausingATenantShowsUpOnItsRegion(t *testing.T) {
	client := tests.New(t)
	_, region := activeTenant(client)
	tests.FakeAWS(client).DisableTenantByAWS("eu-west-1", *region.SesTenantName)

	check(guardrails.SyncTenantStatuses(client.Context()))

	if status := regionNow(client, region).SesTenantAwsStatus; status == nil || *status != aws.SendingDisabled {
		t.Errorf("AWS status = %v", status)
	}
}

// provisioningTenant is a new tenant's region, waiting for its provisioning run, next to a tenant already on the
// account.
func provisioningTenant(client *laraveltest.Client) (models.AwsConnection, models.Workspace, models.WorkspaceRegion) {
	existing := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	connectionRegionID := tests.TenantRegion(client, &existing, "eu-west-1").ConnectionRegionID
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))

	return must(models.ServingConnection(client.Context())), workspace, provisioningRegion(client, &workspace, connectionRegionID)
}

func provisioningRegion(client *laraveltest.Client, workspace *models.Workspace, connectionRegionID uuid.UUID) models.WorkspaceRegion {
	region := models.WorkspaceRegion{
		WorkspaceID:        workspace.ID,
		ConnectionRegionID: connectionRegionID,
		Region:             "eu-west-1",
		Status:             models.WorkspaceRegionProvisioning,
	}
	check(model.Create(client.Context(), &region))

	return region
}

func TestTenantRegionsGetAnSESTenantWithBothConfigurationSets(t *testing.T) {
	client := tests.New(t)
	connection, workspace, region := provisioningTenant(client)

	workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
		WorkspaceRegionID: region.ID,
		CredentialVersion: connection.CredentialVersion,
	}).AssertCompleted()

	region = regionNow(client, region)
	tenant := "sesame-" + workspace.Slug
	if region.Status != models.WorkspaceRegionActive || *region.SesTenantName != tenant || region.SesTenantARN == nil {
		t.Errorf("region = %s %v %v", region.Status, region.SesTenantName, region.SesTenantARN)
	}
	fake := tests.FakeAWS(client)
	want := []aws.TenantResource{{Kind: aws.ConfigurationSet, Name: tenant}, {Kind: aws.ConfigurationSet, Name: tenant + "-mktg"}}
	if associations := fake.TenantAssociations("eu-west-1", tenant); !slices.Equal(associations, want) {
		t.Errorf("associations = %v", associations)
	}
	if policy := fake.TenantReputationPolicy("eu-west-1", tenant); policy != "arn:aws:ses:eu-west-1:aws:reputation-policy/standard" {
		t.Errorf("policy = %s", policy)
	}
	log := stepLog(client, region.Subject())
	if len(log) != 8 || slices.ContainsFunc(log, func(s models.ProvisionStep) bool { return s.Status != models.StepOK }) {
		t.Errorf("log = %+v; want 8 ok steps", log)
	}
}

func TestTenantProvisioningKeepsToTheControlPlaneRate(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	connection, _, first := provisioningTenant(client)
	regions := []models.WorkspaceRegion{first}
	for range 2 {
		workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
		regions = append(regions, provisioningRegion(client, &workspace, first.ConnectionRegionID))
	}
	must(model.Query[models.PolicyParameter]().WhereEq("key", "aws.control_plane_rps").Update(ctx, db.Values{"value": db.NewJSON(10)}))
	fake := tests.FakeAWS(client)
	before := fake.CallsTo("ses:CreateTenant")

	started := time.Now()
	for _, region := range regions {
		workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
			WorkspaceRegionID: region.ID,
			CredentialVersion: connection.CredentialVersion,
		}).AssertCompleted()
	}

	if created := fake.CallsTo("ses:CreateTenant") - before; created != 3 {
		t.Errorf("tenants created = %d", created)
	}
	if calls, elapsed := 3*8, time.Since(started); elapsed < time.Duration(calls-1)*time.Second/10 {
		t.Errorf("%d calls took %s", calls, elapsed)
	}
}

func TestTenantIdentitiesAreAssociatedWithTheTenant(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace.State(factories.TenantWorkspace))
	region := tests.TenantRegion(client, &workspace, "eu-west-1")
	identity := tests.Identity(client, &region, models.DomainIdentity, "acme.io")

	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: identity.ID})

	if associations := tests.FakeAWS(client).TenantAssociations("eu-west-1", *region.SesTenantName); !slices.Contains(associations, identity.TenantResource()) {
		t.Errorf("associations = %v", associations)
	}
}

func TestDeletingATenantIdentityDissociatesItFirst(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.TenantMember(client, models.Owner)
	region := tests.TenantRegion(client, &workspace, "eu-west-1")
	identity := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: identity.ID})

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/identities/" + identity.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/identities")

	fake := tests.FakeAWS(client)
	if slices.Contains(fake.TenantAssociations("eu-west-1", *region.SesTenantName), identity.TenantResource()) {
		t.Error("the identity is still associated")
	}
	connection := must(models.ServingConnection(ctx))
	if left := must(fake.EmailIdentity(ctx, connection.Target("eu-west-1"), "acme.io")); left != nil {
		t.Errorf("identity left in SES: %+v", left)
	}
}

type tenantSetup struct {
	workspace models.Workspace
	region    models.WorkspaceRegion
	key       string
}

// sendingTenant is an active tenant with acme.io verified, and associated with its SES tenant unless associate
// is false.
func sendingTenant(client *laraveltest.Client, associate bool) tenantSetup {
	ctx := client.Context()
	user, workspace := tests.TenantMember(client, models.Owner)
	check(model.Update(ctx, &workspace, db.Values{"sending_status": models.Active}))
	region := tests.TenantRegion(client, &workspace, "eu-west-1")
	domain := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	if associate {
		workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	}
	check(model.Update(ctx, &domain, db.Values{"status": models.IdentityVerified}))
	_, key := issued(client, &workspace, &user, models.SendScope)

	return tenantSetup{workspace, region, key}
}

func sendAsTenant(client *laraveltest.Client, tenant tenantSetup, to string) models.Message {
	client.WithToken(tenant.key).PostJSON("/v1/send", email(to)).AssertAccepted()

	return must(model.Related[models.Message](&tenant.workspace, "messages").WhereEq("state", models.Queued).First(client.Context()))
}

func TestTenantSendsNameTheirSESTenant(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	message := sendAsTenant(client, sendingTenant(client, true), "a@example.com")

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

	if state := messageNow(client, message).State; state != models.Accepted {
		t.Errorf("state = %s", state)
	}
}

func TestSESRefusesAnIdentityTheTenantDoesntHave(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	message := sendAsTenant(client, sendingTenant(client, false), "a@example.com")

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()

	message = messageNow(client, message)
	if message.State != models.Rejected || *message.StateReason != "ses_rejected:BadRequestException" {
		t.Errorf("message = %s %v", message.State, *message.StateReason)
	}
}

func TestATenantAWSDisabledIsRefusedAtAdmission(t *testing.T) {
	client := tests.New(t)
	tenant := sendingTenant(client, true)
	check(model.Update(client.Context(), &tenant.region, db.Values{"ses_tenant_aws_status": aws.SendingDisabled}))

	client.WithToken(tenant.key).PostJSON("/v1/send", email("a@example.com")).
		AssertConflict().
		AssertJSONPath("error.code", "region")
}

func TestTenantBouncesSuppressInTheWorkspaceOnly(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	queuetest.New(client)
	tenant := sendingTenant(client, true)
	message := sendAsTenant(client, tenant, "bounce@example.com")

	client.Attempt(jobs.SendMessage{MessageID: message.ID}).AssertSucceeded()
	check(client.Tick("ses.ingest"))

	if !must(model.Related[models.Suppression](&tenant.workspace, "suppressions").Exists(ctx)) {
		t.Error("the workspace didn't suppress the bounce")
	}
	connection := must(models.ServingConnection(ctx))
	if suppressed := must(tests.FakeAWS(client).AccountSuppressions(ctx, connection.Target("eu-west-1"))); len(suppressed) != 0 {
		t.Errorf("account suppressions = %v", suppressed)
	}
}

func TestASuspendedWorkspaceIsReadOnly(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	check(model.Update(client.Context(), &workspace, db.Values{"sending_status": models.Suspended}))
	as, suppressions := client.ActingAs(&user), "/w/"+workspace.Slug+"/suppressions"

	as.Get(suppressions).AssertOK()
	as.PostJSON(suppressions, map[string]any{"email": "someone@example.com"}).AssertForbidden()

	client.AssertDatabaseEmpty("suppressions")
}

// host is what an admin does to host a tenant, followed by what its owner does to start sending.
func host(client *laraveltest.Client, admin *models.User, name, domain string) tenantSetup {
	ctx := client.Context()
	client.ActingAs(admin).
		PostJSON("/admin/tenants", map[string]any{"name": name, "region": "eu-west-1", "owner_email": "owner@" + domain}).
		AssertRedirect("/admin/tenants")
	workspace := must(model.Query[models.Workspace]().WhereEq("name", name).First(ctx))
	region := must(model.Related[models.WorkspaceRegion](&workspace, "regions").First(ctx))
	connection := must(models.ServingConnection(ctx))
	workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
		WorkspaceRegionID: region.ID,
		CredentialVersion: connection.CredentialVersion,
	}).AssertCompleted()

	client.ActingAs(admin).
		PostJSON("/admin/tenants/"+workspace.Slug+"/quotas", map[string]any{"region": "eu-west-1", "quota": 5000}).
		AssertRedirect("/admin/tenants/" + workspace.Slug)

	region = regionNow(client, region)
	sender := tests.Identity(client, &region, models.DomainIdentity, domain)
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: sender.ID})
	check(model.Update(ctx, &sender, db.Values{"status": models.IdentityVerified}))
	owner := must(model.Query[models.User]().WhereEq("email", "owner@"+domain).First(ctx))
	_, key := issued(client, &workspace, &owner, models.SendScope)

	return tenantSetup{workspace, region, key}
}

func TestAGuardrailStopsOneTenantWhileItsNeighbourKeepsSending(t *testing.T) {
	client := tests.New(t)
	workflowtest.New(client)
	mailtest.New(client)
	queuetest.New(client)
	tests.ServingRegion(client, "eu-west-1")
	admin := tests.PlatformAdmin(client, models.PlatformOwner)
	acme, globex := host(client, &admin, "Acme", "acme.io"), host(client, &admin, "Globex", "globex.com")
	send := func(tenant tenantSetup, from string) models.Message {
		client.WithToken(tenant.key).
			PostJSON("/v1/send", map[string]any{"from": from, "to": []string{"someone@example.com"}, "subject": "Hi", "text": "Hello"}).
			AssertAccepted()

		return must(model.Related[models.Message](&tenant.workspace, "messages").WhereEq("state", models.Queued).First(client.Context()))
	}

	for _, sent := range []models.Message{send(acme, "hello@acme.io"), send(globex, "hello@globex.com")} {
		client.Attempt(jobs.SendMessage{MessageID: sent.ID}).AssertSucceeded()
		if state := messageNow(client, sent).State; state != models.Accepted {
			t.Fatalf("state = %s", state)
		}
	}

	week(client, &acme.workspace, 1000, 90, 0)
	check(guardrails.PauseUnhealthy(client.Context()))

	if status := workspaceNow(client, acme.workspace).SendingStatus; status != models.Paused {
		t.Errorf("Acme = %s", status)
	}
	if status := sesTenant(client, acme.region); status != aws.SendingDisabled {
		t.Errorf("Acme's SES tenant = %s", status)
	}
	if status := sesTenant(client, globex.region); status != aws.SendingEnabled {
		t.Errorf("Globex's SES tenant = %s", status)
	}

	held := send(acme, "hello@acme.io")
	client.Attempt(jobs.SendMessage{MessageID: held.ID}).AssertReleased()
	if state := messageNow(client, held).State; state != models.Queued {
		t.Errorf("held = %s", state)
	}

	sent := send(globex, "hello@globex.com")
	client.Attempt(jobs.SendMessage{MessageID: sent.ID}).AssertSucceeded()
	if state := messageNow(client, sent).State; state != models.Accepted {
		t.Errorf("sent = %s", state)
	}
	if status := workspaceNow(client, globex.workspace).SendingStatus; status != models.Active {
		t.Errorf("Globex = %s", status)
	}
}
