package feature_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/services/aws/limiter"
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

func TestWiringCreatesTheEventPipeline(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	started := workflowtest.New(client)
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

	workspaceRegion := must(model.Query[models.WorkspaceRegion]().WhereEq("connection_region_id", region.ID).First(ctx))
	if workspaceRegion.WorkspaceID != *connection.WorkspaceID || workspaceRegion.Status != models.WorkspaceRegionProvisioning {
		t.Errorf("workspace region = %s", workspaceRegion.Status)
	}
	started.AssertStarted(func(w workflows.ProvisionWorkspaceRegion) bool { return w.WorkspaceRegionID == workspaceRegion.ID })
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

// wired connects and wires eu-west-1, leaving its workspace region provisioning.
func wired(client *laraveltest.Client) (models.AwsConnection, models.WorkspaceRegion) {
	ctx := client.Context()
	workflowtest.New(client)
	connection := connect(client, "eu-west-1")
	region := must(connection.SortedRegions(ctx))[0]

	workflowtest.Start(client, workflows.WireRegion{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
	}).AssertCompleted()

	return connection, must(model.Query[models.WorkspaceRegion]().WhereEq("connection_region_id", region.ID).First(ctx))
}

func TestProvisioningCreatesBothConfigurationSets(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	connection, workspaceRegion := wired(client)
	workspace := must(model.Find[models.Workspace](ctx, workspaceRegion.WorkspaceID))

	workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
		WorkspaceRegionID: workspaceRegion.ID,
		CredentialVersion: connection.CredentialVersion,
	}).AssertCompleted()

	transactional, marketing := "sesame-"+workspace.Slug, "sesame-"+workspace.Slug+"-mktg"
	workspaceRegion = must(model.Find[models.WorkspaceRegion](ctx, workspaceRegion.ID))
	if workspaceRegion.Status != models.WorkspaceRegionActive || *workspaceRegion.ConfigSet != transactional || *workspaceRegion.MktgConfigSet != marketing {
		t.Errorf("workspace region = %s, %s, %s", workspaceRegion.Status, *workspaceRegion.ConfigSet, *workspaceRegion.MktgConfigSet)
	}

	fake := tests.FakeAWS(client)
	events, _ := fake.EventDestination("eu-west-1", transactional, "sesame-events")
	if events.TopicARN != "arn:aws:sns:eu-west-1:123456789012:sesame-events" ||
		!slices.Contains(events.EventTypes, "BOUNCE") || slices.Contains(events.EventTypes, "OPEN") {
		t.Errorf("transactional destination = %+v", events)
	}
	engagement, _ := fake.EventDestination("eu-west-1", marketing, "sesame-events")
	if !slices.Contains(engagement.EventTypes, "CLICK") {
		t.Errorf("marketing destination = %+v", engagement)
	}

	log := stepLog(client, workspaceRegion.Subject())
	if len(log) != 4 || slices.ContainsFunc(log, func(s models.ProvisionStep) bool { return s.Status != models.StepOK }) {
		t.Errorf("log = %+v; want 4 ok steps", log)
	}
}

func TestProvisioningAgainChangesNothing(t *testing.T) {
	client := tests.New(t)
	connection, workspaceRegion := wired(client)

	for range 2 {
		workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
			WorkspaceRegionID: workspaceRegion.ID,
			CredentialVersion: connection.CredentialVersion,
		}).AssertCompleted()
	}

	fake := tests.FakeAWS(client)
	if created, updated := fake.CallsTo("ses:CreateConfigurationSetEventDestination"), fake.CallsTo("ses:UpdateConfigurationSetEventDestination"); created != 2 || updated != 0 {
		t.Errorf("destination calls = %d created, %d updated; want 2, 0", created, updated)
	}
}

func TestProvisioningNamesAMissingPermission(t *testing.T) {
	client := tests.New(t)
	connection, workspaceRegion := wired(client)
	tests.FakeAWS(client).Deny("ses:CreateConfigurationSet")

	workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
		WorkspaceRegionID: workspaceRegion.ID,
		CredentialVersion: connection.CredentialVersion,
	}).AssertFailed().AssertStepTries("create transactional configuration set", 1)

	workspaceRegion = must(model.Find[models.WorkspaceRegion](client.Context(), workspaceRegion.ID))
	if workspaceRegion.Status != models.WorkspaceRegionFailed ||
		*workspaceRegion.ProvisionError != "access denied — add ses:CreateConfigurationSet to the IAM policy" {
		t.Errorf("workspace region = %s, %q", workspaceRegion.Status, *workspaceRegion.ProvisionError)
	}
}

func TestASupersededProvisioningRunLeavesTheRegionAlone(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	connection, workspaceRegion := wired(client)
	stale := connection.CredentialVersion
	check(model.Update(ctx, &connection, db.Values{"credential_version": stale + 1}))

	workflowtest.Start(client, workflows.ProvisionWorkspaceRegion{
		WorkspaceRegionID: workspaceRegion.ID,
		CredentialVersion: stale,
	}).AssertFailed()

	workspaceRegion = must(model.Find[models.WorkspaceRegion](ctx, workspaceRegion.ID))
	if workspaceRegion.Status != models.WorkspaceRegionProvisioning || workspaceRegion.ProvisionError != nil {
		t.Errorf("workspace region = %s, %v; want untouched", workspaceRegion.Status, workspaceRegion.ProvisionError)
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
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) { c.WorkspaceID = &workspace.ID })

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"eu-west-1", "us-east-1", "ap-south-1"},
		Discover:          true,
	}).AssertCompleted()

	regions := must(model.Related[models.ConnectionRegion](&connection, "regions").OrderBy("region").Pluck[string](ctx, "region"))
	if !slices.Equal(regions, []string{"ap-south-1", "eu-west-1"}) {
		t.Errorf("regions = %v; want [ap-south-1 eu-west-1]", regions)
	}
	started.AssertStartedTimes[workflows.WireRegion](2)
}
