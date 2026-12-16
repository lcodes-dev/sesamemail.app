package feature_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/aws/limiter"
	"app/database/factories"
	"app/models"
	"app/tests"
	"app/workflows"
)

// connect runs ConnectAws for a new connection to completion. It needs a workflow fake, so the regions it wires
// are only recorded.
func connect(client *laraveltest.Client, regions ...string) models.AwsConnection {
	tests.FastControlPlane(client)
	connection := client.Create(factories.AwsConnection)

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           regions,
	}).AssertCompleted()

	return must(model.Find[models.AwsConnection](client.Context(), connection.ID))
}

func stepLog(client *laraveltest.Client, subjects ...models.Subject) []models.ProvisionStep {
	return must(models.StepsOf(client.Context(), subjects...))
}

func TestConnectingReadsTheAccountInEachRegion(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)

	connection := connect(client, "eu-west-1", "us-east-1")

	if connection.Status != models.ConnectionReady || *connection.AccountID != "123456789012" || connection.LastVerifiedAt == nil {
		t.Errorf("connection = %v, %v, %v; want ready on 123456789012", connection.Status, *connection.AccountID, connection.LastVerifiedAt)
	}

	regions := must(connection.SortedRegions(client.Context()))
	if regions[0].Region != "eu-west-1" || regions[0].Status != models.RegionProduction || regions[0].Max24h != 50_000 {
		t.Errorf("first region = %s %s %v", regions[0].Region, regions[0].Status, regions[0].Max24h)
	}
	if regions[1].Status != models.RegionSandbox || regions[1].MaxRate != 1 {
		t.Errorf("second region = %s %v", regions[1].Status, regions[1].MaxRate)
	}

	var log []string
	for _, step := range stepLog(client, connection.Subject()) {
		log = append(log, step.Label+": "+*step.Detail)
	}
	want := []string{
		"sts:GetCallerIdentity: account 123456789012",
		"ses:GetAccount eu-west-1: production · 50,000 / day",
		"ses:GetAccount us-east-1: sandbox · 200 / day",
	}
	// The regions are read at the same time, so they log in the order they answer.
	slices.Sort(log[1:])
	if !slices.Equal(log, want) {
		t.Errorf("log = %q; want %q", log, want)
	}

	started.AssertStartedTimes[workflows.WireRegion](2)
	for _, region := range regions {
		started.AssertStarted(func(w workflows.WireRegion) bool { return w.ConnectionRegionID == region.ID })
	}
}

func TestAnAWSAccountConnectsToOneWorkspaceOnly(t *testing.T) {
	client := tests.New(t)
	workflowtest.New(client)
	tests.FastControlPlane(client)
	client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
		c.AccountID = new("123456789012")
		c.Status = models.ConnectionReady
	})
	connection := client.Create(factories.AwsConnection)

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1"},
	}).AssertFailed().AssertStepTries("verify identity", 1)

	connection = must(model.Find[models.AwsConnection](client.Context(), connection.ID))
	if connection.Status != models.ConnectionFailed || *connection.LastError != "this AWS account is already connected to Sesame" {
		t.Errorf("connection = %s, %q", connection.Status, *connection.LastError)
	}
	if connection.AccountID != nil {
		t.Errorf("account = %s; want none", *connection.AccountID)
	}
	client.AssertDatabaseEmpty("connection_regions")
}

func TestWiringCreatesTheEventPipelineAndBothConfigurationSets(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	workflowtest.New(client)
	connection := connect(client, "eu-west-1")
	region := must(connection.SortedRegions(ctx))[0]

	workflowtest.Start(client, workflows.WireRegion{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
	}).AssertCompleted()

	region = must(model.Find[models.ConnectionRegion](ctx, region.ID))
	if region.WiringStatus != models.WiringReady || region.SubscriptionARN == nil {
		t.Errorf("region = %s, subscription %v", region.WiringStatus, region.SubscriptionARN)
	}
	if *region.TopicARN != "arn:aws:sns:eu-west-1:123456789012:sesame-events" {
		t.Errorf("topic = %s", *region.TopicARN)
	}
	if *region.QueueURL != "https://sqs.eu-west-1.amazonaws.com/123456789012/sesame-events" {
		t.Errorf("queue = %s", *region.QueueURL)
	}

	fake := tests.FakeAWS(client)
	for call, want := range map[string]int{
		"sns:CreateTopic":                     1,
		"sqs:CreateQueue":                     2,
		"sns:Subscribe":                       1,
		"ses:PutAccountSuppressionAttributes": 1,
	} {
		if got := fake.CallsTo(call); got != want {
			t.Errorf("%s calls = %d; want %d", call, got, want)
		}
	}

	steps := stepLog(client, connection.Subject())
	if slices.ContainsFunc(steps, func(s models.ProvisionStep) bool { return s.Status != models.StepOK }) {
		t.Error("a step isn't ok")
	}
	if !slices.ContainsFunc(steps, func(s models.ProvisionStep) bool { return s.Label == "sqs:CreateQueue sesame-events-dlq · eu-west-1" }) {
		t.Error("no dead-letter queue step")
	}

	workspace := must(model.Find[models.Workspace](ctx, region.WorkspaceID))
	transactional, marketing := "sesame-"+workspace.Slug, "sesame-"+workspace.Slug+"-mktg"
	if *region.ConfigSet != transactional || *region.MktgConfigSet != marketing {
		t.Errorf("configuration sets = %s, %s", *region.ConfigSet, *region.MktgConfigSet)
	}
	events, _ := fake.EventDestination("eu-west-1", transactional, "sesame-events")
	if events.TopicARN != "arn:aws:sns:eu-west-1:123456789012:sesame-events" ||
		!slices.Contains(events.EventTypes, "BOUNCE") || slices.Contains(events.EventTypes, "OPEN") {
		t.Errorf("transactional destination = %+v", events)
	}
	engagement, _ := fake.EventDestination("eu-west-1", marketing, "sesame-events")
	if !slices.Contains(engagement.EventTypes, "CLICK") {
		t.Errorf("marketing destination = %+v", engagement)
	}
}

func TestAMissingPermissionFailsTheRegionAndNamesTheAction(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	workflowtest.New(client)
	connection := connect(client, "eu-west-1")
	region := must(connection.SortedRegions(ctx))[0]
	tests.FakeAWS(client).Deny("sns:CreateTopic")

	workflowtest.Start(client, workflows.WireRegion{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
	}).AssertFailed().AssertStepTries("create topic", 1)

	const denied = "access denied — add sns:CreateTopic to the IAM policy"
	region = must(model.Find[models.ConnectionRegion](ctx, region.ID))
	if region.WiringStatus != models.WiringFailed || *region.WiringError != denied {
		t.Errorf("region = %s, %q", region.WiringStatus, *region.WiringError)
	}

	steps := stepLog(client, connection.Subject())
	failed := steps[slices.IndexFunc(steps, func(s models.ProvisionStep) bool { return s.Status == models.StepFailed })]
	if failed.Label != "sns:CreateTopic sesame-events · eu-west-1" || *failed.Detail != denied {
		t.Errorf("failed step = %s: %q", failed.Label, *failed.Detail)
	}
}

func TestARunStopsOnceNewerCredentialsAreSaved(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	workflowtest.New(client)
	tests.FastControlPlane(client)
	connection := client.Create(factories.AwsConnection)
	stale := connection.CredentialVersion
	check(model.Update(ctx, &connection, db.Values{"credential_version": stale + 1}))

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: stale,
		Regions:           []string{"eu-west-1"},
	}).AssertFailed().AssertStepTries("verify identity", 1)

	connection = must(model.Find[models.AwsConnection](ctx, connection.ID))
	if connection.Status != models.ConnectionPending || connection.LastError != nil || connection.AccountID != nil {
		t.Errorf("connection = %s, %v, %v; want untouched", connection.Status, connection.LastError, connection.AccountID)
	}
}

func TestThrottledStepsGetALargerRetryBudget(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	workflowtest.New(client)
	connection := client.Create(factories.AwsConnection)
	must(model.Query[models.PolicyParameter]().
		WhereEq("key", "aws.control_plane_rps").
		Update(ctx, db.Values{"value": db.NewJSON(0.0001)}))
	check(limiter.Acquire(ctx, connection.ID.String(), "eu-west-1", 0))

	run := workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1"},
	})
	for range 3 {
		client.Travel(6 * time.Second)
		run.Advance()
	}
	run.AssertRetrying("read account eu-west-1")

	steps := stepLog(client, connection.Subject())
	line := steps[slices.IndexFunc(steps, func(s models.ProvisionStep) bool { return s.Label == "ses:GetAccount eu-west-1" })]
	if line.Status != models.StepRunning {
		t.Errorf("line = %s; want running", line.Status)
	}
}

// connectedRegion connects eu-west-1, leaving it to be wired.
func connectedRegion(client *laraveltest.Client) (models.AwsConnection, models.ConnectionRegion) {
	workflowtest.New(client)
	connection := connect(client, "eu-west-1")

	return connection, must(connection.SortedRegions(client.Context()))[0]
}

func TestWiringAgainChangesNothing(t *testing.T) {
	client := tests.New(t)
	connection, region := connectedRegion(client)

	for range 2 {
		workflowtest.Start(client, workflows.WireRegion{
			ConnectionRegionID: region.ID,
			CredentialVersion:  connection.CredentialVersion,
		}).AssertCompleted()
	}

	fake := tests.FakeAWS(client)
	if created, updated := fake.CallsTo("ses:CreateConfigurationSetEventDestination"), fake.CallsTo("ses:UpdateConfigurationSetEventDestination"); created != 2 || updated != 0 {
		t.Errorf("destination calls = %d created, %d updated; want 2, 0", created, updated)
	}
}

func TestWiringNamesAMissingSesPermission(t *testing.T) {
	client := tests.New(t)
	connection, region := connectedRegion(client)
	tests.FakeAWS(client).Deny("ses:CreateConfigurationSet")

	workflowtest.Start(client, workflows.WireRegion{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
	}).AssertFailed().AssertStepTries("create transactional configuration set", 1)

	region = must(model.Find[models.ConnectionRegion](client.Context(), region.ID))
	if region.WiringStatus != models.WiringFailed ||
		*region.WiringError != "access denied — add ses:CreateConfigurationSet to the IAM policy" {
		t.Errorf("region = %s, %q", region.WiringStatus, *region.WiringError)
	}
}

func TestASupersededWiringRunLeavesTheRegionAlone(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	connection, region := connectedRegion(client)
	stale := connection.CredentialVersion
	check(model.Update(ctx, &connection, db.Values{"credential_version": stale + 1}))

	workflowtest.Start(client, workflows.WireRegion{
		ConnectionRegionID: region.ID,
		CredentialVersion:  stale,
	}).AssertFailed()

	region = must(model.Find[models.ConnectionRegion](ctx, region.ID))
	if region.WiringStatus != models.WiringPending || region.WiringError != nil {
		t.Errorf("region = %s, %v; want untouched", region.WiringStatus, region.WiringError)
	}
}

func TestADifferentAccountIsRefusedWhileDomainsRemain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	workflowtest.New(client)
	tests.FastControlPlane(client)
	workspace := client.Create(factories.Workspace)
	region := tests.SendingRegion(client, &workspace, "eu-west-1")
	connection := *must(models.ConnectionOf(ctx, &workspace))
	identity := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	check(model.Update(ctx, &identity, db.Values{"account_id": "999999999999"}))

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1"},
	}).AssertFailed()

	connection = must(model.Find[models.AwsConnection](ctx, connection.ID))
	if connection.Status != models.ConnectionFailed || !strings.Contains(*connection.LastError, "another AWS account") {
		t.Errorf("connection = %s, %v", connection.Status, connection.LastError)
	}
}

func TestDiscoveryKeepsTheRegionsTheAccountUses(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	workspace := client.Create(factories.Workspace, func(w *models.Workspace) { w.HomeRegion = "ap-south-1" })
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) { c.WorkspaceID = workspace.ID })

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1", "us-east-1", "ap-south-1"},
		Discover:          true,
	}).AssertCompleted()

	regions := must(connection.Regions().OrderBy("region").Pluck[string](ctx, "region"))
	if !slices.Equal(regions, []string{"ap-south-1", "eu-west-1"}) {
		t.Errorf("regions = %v; want [ap-south-1 eu-west-1]", regions)
	}
	archived := must(model.Query[models.ConnectionRegion]().WhereEq("aws_connection_id", connection.ID).WhereNotNull("archived_at").Count(ctx))
	if archived != 1 {
		t.Errorf("archived = %d; want 1", archived)
	}
	started.AssertStartedTimes[workflows.WireRegion](2)
}

func TestDiscoverySkipsDisabledOptInRegions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	tests.FakeAWS(client).DisableRegion("eu-south-1")

	workspace := client.Create(factories.Workspace, func(w *models.Workspace) { w.HomeRegion = "eu-west-1" })
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) { c.WorkspaceID = workspace.ID })

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1", "eu-south-1"},
		Discover:          true,
	}).AssertCompleted()

	connection = must(model.Find[models.AwsConnection](ctx, connection.ID))
	if connection.Status != models.ConnectionReady {
		t.Fatalf("connection status = %s, want ready", connection.Status)
	}
	regions := must(connection.Regions().OrderBy("region").Pluck[string](ctx, "region"))
	if !slices.Equal(regions, []string{"eu-west-1"}) {
		t.Errorf("regions = %v; want [eu-west-1]", regions)
	}
	for _, step := range stepLog(client, connection.Subject()) {
		if step.Label == "ses:GetAccount eu-south-1" {
			t.Errorf("unexpected step log for disabled region: %+v", step)
		}
	}
	started.AssertStartedTimes[workflows.WireRegion](1)
}

func TestSwitchingAccountsArchivesTheOldRegions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	workflowtest.New(client)
	tests.FastControlPlane(client)
	workspace := client.Create(factories.Workspace)
	old := tests.SendingRegion(client, &workspace, "eu-west-1")
	connection := *must(models.ConnectionOf(ctx, &workspace))
	check(model.Update(ctx, &connection, db.Values{"account_id": "999999999999"}))

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1"},
	}).AssertCompleted()

	if must(model.Find[models.ConnectionRegion](ctx, old.ID)).ArchivedAt == nil {
		t.Error("the old region isn't archived")
	}
	live := must(workspace.Regions().First(ctx))
	if live.ID == old.ID || live.Region != "eu-west-1" {
		t.Errorf("live region = %s %s; want a new eu-west-1", live.ID, live.Region)
	}
}

func TestTestingAgainLeavesWiredRegionsSending(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	s := sendingWorkspace(client)
	connection := must(models.ConnectionOf(client.Context(), &s.workspace))

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1"},
	}).AssertCompleted()

	region := must(model.Find[models.ConnectionRegion](client.Context(), s.region.ID))
	if region.WiringStatus != models.WiringReady {
		t.Errorf("wiring = %s; want ready", region.WiringStatus)
	}
	started.AssertStartedTimes[workflows.WireRegion](0)
	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).AssertAccepted()
}

func TestAFailedRegionIsWiredAgainWhenTestedAgain(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	s := sendingWorkspace(client)
	check(model.Update(client.Context(), &s.region, db.Values{"wiring_status": models.WiringFailed, "wiring_error": "boom"}))
	connection := must(models.ConnectionOf(client.Context(), &s.workspace))

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1"},
	}).AssertCompleted()

	started.AssertStarted(func(w workflows.WireRegion) bool { return w.ConnectionRegionID == s.region.ID })
}

func TestAddingTwoRegionsBackToBackWiresBoth(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SES_REGIONS": "eu-west-1,us-east-1,eu-central-1"}))
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	connection := must(models.ConnectionOf(client.Context(), &workspace))
	added := []string{"us-east-1", "eu-central-1"}

	for _, region := range added {
		client.ActingAs(&user).WithoutRedirects().
			PostJSON("/w/"+workspace.Slug+"/connection-regions", map[string]any{"region": region}).
			AssertStatus(http.StatusFound)
	}
	for _, region := range added {
		started.AssertStarted(func(w workflows.EnableRegion) bool { return w.Region == region })
		workflowtest.Start(client, workflows.EnableRegion{
			ConnectionID: connection.ID, CredentialVersion: connection.CredentialVersion, Region: region,
		}).AssertCompleted()
	}

	for _, name := range added {
		region := must(connection.Regions().WhereEq("region", name).First(client.Context()))
		started.AssertStarted(func(w workflows.WireRegion) bool { return w.ConnectionRegionID == region.ID })
	}
}
