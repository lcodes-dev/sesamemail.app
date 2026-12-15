package feature_test

import (
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/tests"
	"app/workflows"
)

func roleForm() map[string]any {
	return map[string]any{
		"method":   "assume_role",
		"role_arn": "arn:aws:iam::123456789012:role/SesameAccess",
	}
}

func multiRegion(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{"SES_REGIONS": "eu-west-1,us-east-1"}))
}

func connectionOf(client *laraveltest.Client, workspace *models.Workspace) models.AwsConnection {
	return *must(models.ConnectionOf(client.Context(), workspace))
}

func TestOwnersSeeEveryConnectionMethod(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)

	response := client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertOK().
		AssertInertia("aws_connections/Create").
		AssertProp("methods.assume_role", true).
		AssertProp("methods.static", true).
		AssertProp("methods.workload", true).
		AssertProp("workload_account", "123456789012").
		AssertProp("problem", nil)

	if id := response.Prop[string]("external_id"); !strings.HasPrefix(id, "sesame-") {
		t.Errorf("external_id = %q", id)
	}
}

func TestRolesNeedThisServersOwnCredentials(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	tests.FakeAWS(client).WithoutWorkloadCredentials()
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("methods.assume_role", false).
		AssertProp("methods.workload", false).
		AssertProp("workload_account", nil)

	as.PostJSON("/w/"+workspace.Slug+"/aws-connections", roleForm()).
		AssertUnprocessable().
		AssertInvalid("method")
}

func TestDevelopersCannotConnectAWS(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)
	as := client.ActingAs(&user)

	as.Get("/w/" + workspace.Slug + "/aws-connections/create").AssertForbidden()
	as.PostJSON("/w/"+workspace.Slug+"/aws-connections", roleForm()).AssertForbidden()

	client.AssertDatabaseEmpty("aws_connections")
}

func TestSavingARoleStartsTheAccessCheck(t *testing.T) {
	client := multiRegion(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&user)

	externalID := as.Get("/w/" + workspace.Slug + "/aws-connections/create").Prop[string]("external_id")
	as.PostJSON("/w/"+workspace.Slug+"/aws-connections", roleForm()).
		AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")

	connection := connectionOf(client, &workspace)
	if connection.Status != models.ConnectionPending || connection.CredentialMode != models.AssumeRole {
		t.Errorf("connection = %s, %s", connection.Status, connection.CredentialMode)
	}
	if *connection.RoleARN != "arn:aws:iam::123456789012:role/SesameAccess" || connection.ExternalID.Value != externalID {
		t.Errorf("connection = %s, %s; want the role with external ID %s", *connection.RoleARN, connection.ExternalID.Value, externalID)
	}

	started.AssertStarted(func(w workflows.ConnectAws) bool {
		return w.ConnectionID == connection.ID && w.Discover && slices.Equal(w.Regions, []string{"eu-west-1", "us-east-1"})
	})
}

func TestTheLogPageShowsEachStep(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Admin)
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) { c.WorkspaceID = workspace.ID })
	must(workflows.RecordAWSCall(ctx, connection.Subject(), "sts:GetCallerIdentity",
		func() (struct{}, error) { return struct{}{}, nil },
		func(struct{}) *string { return new("account 123456789012") }))

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/"+connection.ID.String()).
		AssertOK().
		AssertInertia("aws_connections/Show").
		AssertProp("connection.status", "pending").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("steps", 1).First("steps", func(step *webtest.JSON) {
				step.Equals("label", "sts:GetCallerIdentity").Equals("status", "ok").Equals("detail", "account 123456789012").Etc()
			})
		})
}

func TestAccessKeysAreStoredEncrypted(t *testing.T) {
	client := tests.New(t)
	workflowtest.New(client)
	user, workspace := tests.Member(client, models.Admin)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections", map[string]any{
		"method":            "static",
		"access_key_id":     "AKIAXQ4Z7N2PLKD3F6WE",
		"secret_access_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}).AssertRedirectContains("/aws-connections/")

	connection := connectionOf(client, &workspace)
	if connection.CredentialMode != models.StaticKeys || connection.SecretAccessKey.Value != "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" {
		t.Errorf("connection = %s with secret %q", connection.CredentialMode, connection.SecretAccessKey.Value)
	}
	if connection.ExternalID != nil {
		t.Error("a static connection kept an external ID")
	}

	stored := must(db.Table("aws_connections").Value[string](client.Context(), "secret_access_key"))
	if strings.Contains(stored, "EXAMPLEKEY") {
		t.Errorf("stored secret = %q; want it encrypted", stored)
	}
}

func TestSaasWorkspacesUseARoleOrAccessKeys(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("methods.assume_role", true).
		AssertProp("methods.static", true).
		AssertProp("methods.workload", false)

	as.PostJSON("/w/"+workspace.Slug+"/aws-connections", map[string]any{"method": "workload"}).
		AssertUnprocessable().AssertInvalid("method")
	as.PostJSON("/w/"+workspace.Slug+"/aws-connections", accessKeys()).AssertRedirectContains("/aws-connections/")

	for _, run := range started.Started[workflows.ConnectAws]() {
		workflowtest.Start(client, run).AssertCompleted()
	}
	if connection := connectionOf(client, &workspace); connection.Status != models.ConnectionReady || connection.CredentialsSavedAt == nil {
		t.Errorf("connection = %s, saved at %v", connection.Status, connection.CredentialsSavedAt)
	}
}

func TestRootAccountKeysAreRefused(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.FakeAWS(client).AsRoot()
	as := client.ActingAs(&user)

	as.PostJSON("/w/"+workspace.Slug+"/aws-connections", accessKeys()).AssertRedirectContains("/aws-connections/")
	workflowtest.Start(client, started.Started[workflows.ConnectAws]()[0]).AssertFailed()

	if connection := connectionOf(client, &workspace); connection.Status != models.ConnectionFailed {
		t.Errorf("status = %s", connection.Status)
	}
	as.Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("problem.detail", "Use an IAM user's keys, not the root account's.")
}

func accessKeys() map[string]any {
	return map[string]any{
		"method":            "static",
		"access_key_id":     "AKIAXQ4Z7N2PLKD3F6WE",
		"secret_access_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}
}

func TestStaticKeysCanBeTurnedOff(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"ALLOW_STATIC_KEYS": "false"}))
	user, workspace := tests.Member(client, models.Owner)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/create").AssertProp("methods.static", false)
}

func TestManagedSendingGoesStraightToOverview(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections", map[string]any{"method": "workload"}).
		AssertRedirect("/w/" + workspace.Slug + "/overview")

	if connection := connectionOf(client, &workspace); connection.CredentialMode != models.Workload {
		t.Errorf("credential mode = %s", connection.CredentialMode)
	}
	started.AssertStarted(func(w workflows.ConnectAws) bool { return w.Discover })
}

func TestReconnectingReplacesTheCredentials(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)

	for _, form := range []map[string]any{roleForm(), {"method": "workload"}} {
		client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections", form).AssertRedirectContains("/w/" + workspace.Slug)
	}

	connections := must(model.Query[models.AwsConnection]().Get(client.Context()))
	if len(connections) != 1 {
		t.Fatalf("connections = %d; want 1", len(connections))
	}
	connection := connections[0]
	if connection.AccountID != nil || connection.CredentialMode != models.Workload || connection.CredentialVersion != 2 || connection.RoleARN != nil {
		t.Errorf("connection = %s v%d, role %v, account %v", connection.CredentialMode, connection.CredentialVersion, connection.RoleARN, connection.AccountID)
	}
	started.AssertStartedTimes[workflows.ConnectAws](2)
}

func TestOtherWorkspacesConnectionsAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	other := client.Create(factories.AwsConnection)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/aws-connections/" + other.ID.String()).AssertNotFound()
}

func TestSwitchingToYourOwnAccountLaterKeepsTheRegions(t *testing.T) {
	client := multiRegion(t)
	ctx := client.Context()
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
		c.WorkspaceID = workspace.ID
		c.CredentialMode = models.Workload
	})
	check(model.Create(ctx, &models.ConnectionRegion{
		AwsConnectionID: connection.ID,
		WorkspaceID:     workspace.ID,
		Region:          "us-east-1",
		Status:          models.RegionProduction,
		WiringStatus:    models.WiringReady,
	}))

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections", roleForm()).AssertRedirectContains("/aws-connections/create")

	if connection := connectionOf(client, &workspace); connection.CredentialMode != models.AssumeRole {
		t.Errorf("credential mode = %s", connection.CredentialMode)
	}
	started.AssertStarted(func(w workflows.ConnectAws) bool {
		return !w.Discover && slices.Equal(w.Regions, []string{"us-east-1"})
	})
}

func TestARefusedRoleIsExplainedWithItsLikelyFix(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
		c.WorkspaceID = workspace.ID
		c.CredentialMode = models.AssumeRole
		c.RoleARN = new("arn:aws:iam::482109371123:role/SesameAccess")
		c.Status = models.ConnectionFailed
		c.LastError = new("access denied — add sts:GetCallerIdentity to the IAM policy")
	})

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("connection.role_arn", "arn:aws:iam::482109371123:role/SesameAccess").
		AssertProp("problem.title", "Sesame couldn’t assume this role").
		AssertProp("problem.code", "AccessDenied · sts:AssumeRole")
}

// connected is a member's workspace with a connection in two regions and one line in its setup log.
func connected(client *laraveltest.Client, role models.Role) (models.User, models.Workspace, models.AwsConnection) {
	user, workspace := tests.Member(client, role)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	tests.SendingRegion(client, &workspace, "us-east-1")
	connection := connectionOf(client, &workspace)
	must(workflows.RecordAWSCall(client.Context(), connection.Subject(), "sts:GetCallerIdentity",
		func() (struct{}, error) { return struct{}{}, nil }, workflows.NoCallDetail))

	return user, workspace, connection
}

func TestRetestingChecksEveryRegionAgain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	started := workflowtest.New(client)
	user, workspace, connection := connected(client, models.Owner)
	check(model.Update(ctx, &connection, db.Values{"status": models.ConnectionFailed, "last_error": "access denied"}))
	show := "/w/" + workspace.Slug + "/aws-connections/" + connection.ID.String()

	client.ActingAs(&user).Post(show+"/verifications", nil).AssertRedirect(show)

	started.AssertStarted(func(w workflows.ConnectAws) bool {
		return w.ConnectionID == connection.ID && slices.Equal(w.Regions, []string{"eu-west-1", "us-east-1"})
	})
	if steps := stepLog(client, connection.Subject()); len(steps) != 0 {
		t.Errorf("log = %+v; want it cleared", steps)
	}
	connection = must(model.Find[models.AwsConnection](ctx, connection.ID))
	if connection.Status != models.ConnectionPending || connection.LastError != nil {
		t.Errorf("connection = %s, %v", connection.Status, connection.LastError)
	}
}

func TestRetestingWhileATestRunsKeepsItsLog(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, connection := connected(client, models.Owner)
	check(model.Update(client.Context(), &connection, db.Values{"status": models.ConnectionPending}))
	show := "/w/" + workspace.Slug + "/aws-connections/" + connection.ID.String()

	client.ActingAs(&user).Post(show+"/verifications", nil).AssertRedirect(show)

	started.AssertNothingStarted()
	if steps := stepLog(client, connection.Subject()); len(steps) != 1 {
		t.Errorf("log = %+v; want it kept", steps)
	}
}

func TestDevelopersCannotRetest(t *testing.T) {
	client := tests.New(t)
	user, workspace, connection := connected(client, models.Developer)

	client.ActingAs(&user).Post("/w/"+workspace.Slug+"/aws-connections/"+connection.ID.String()+"/verifications", nil).AssertForbidden()
}

func TestAdminsSeeTheConnectionAndItsRegions(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Admin)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	connection := connectionOf(client, &workspace)

	response := client.ActingAs(&user).Get("/w/"+workspace.Slug+"/settings/aws").
		AssertOK().
		AssertInertia("settings/Aws").
		AssertProp("connection.id", connection.ID.String()).
		AssertProp("connection.credential_mode", "assume_role").
		AssertPropMissing("connection.external_id").
		AssertPropMissing("connection.secret_access_key").
		AssertProp("regions.0.region", "eu-west-1")

	if id := response.Prop[string]("external_id"); !strings.HasPrefix(id, "sesame-") {
		t.Errorf("external_id = %q", id)
	}
}

func TestDevelopersCannotSeeTheConnection(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Developer)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/settings/aws").AssertForbidden()
}

func TestOnlyThoseWhoManageTheConnectionSeeIt(t *testing.T) {
	client := tests.New(t)
	user, workspace, connection := connected(client, models.Developer)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/aws-connections/" + connection.ID.String()).AssertForbidden()
}
