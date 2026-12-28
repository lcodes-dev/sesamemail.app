package feature_test

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/workflowtest"

	"app/aws/iam"
	"app/models"
	"app/onboarding"
	"app/services"
	"app/tests"
	"app/workflows"
)

const (
	stackID     = "arn:aws:cloudformation:us-east-1:123456789012:stack/Sesame-acme/0b1c2d3e"
	stackRole   = "arn:aws:iam::123456789012:role/SesameAccess-0b1c2d3e"
	responseURL = "https://cloudformation-custom-resource-response-useast1.s3.amazonaws.com/answer"
)

func onboardingClient(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	env := map[string]string{"AWS_TEMPLATE_BUCKET": "sesame-templates", "AWS_REGION": "us-east-1"}

	return tests.New(t, append(with, laraveltest.Env(env))...)
}

// stackRequest is what CloudFormation posts when a customer's stack creates, updates or deletes the connection
// resource.
func stackRequest(requestType, externalID string) map[string]any {
	request := map[string]any{
		"RequestType":       requestType,
		"ResponseURL":       responseURL,
		"StackId":           stackID,
		"RequestId":         "request-" + requestType,
		"LogicalResourceId": "SesameConnection",
		"ResourceProperties": map[string]any{
			"ServiceToken":    "arn:aws:sns:us-east-1:123456789012:sesame-onboarding",
			"RoleArn":         stackRole,
			"AccountId":       "123456789012",
			"ExternalId":      externalID,
			"TemplateVersion": strconv.Itoa(iam.TemplateVersion),
		},
	}
	if requestType != "Create" {
		request["PhysicalResourceId"] = stackRole
	}

	return request
}

func postStack(client *laraveltest.Client, request map[string]any) {
	tests.FakeAWS(client).Deliver("us-east-1", services.DefaultOnboardingTopic, request)
	deliverOnboarding(client)
}

// launch opens the console link in us-east-1, as the Connect AWS page does, and returns the external ID it carries.
func launch(client *laraveltest.Client) (models.User, models.Workspace, string) {
	user, workspace := tests.Member(client, models.Owner)
	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections/stacks", map[string]string{"region": "us-east-1"}).
		AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")

	return user, workspace, connectionOf(client, &workspace).ExternalID.Value
}

// finish runs the connection checks the callback started, as the queue worker would.
func finish(client *laraveltest.Client, started *workflowtest.Fake) {
	for _, run := range started.Started[workflows.ConnectAws]() {
		workflowtest.Start(client, run).AssertCompleted()
	}
}

func answers(t *testing.T, fake *httpclienttest.Fake) []map[string]string {
	var answers []map[string]string
	for _, request := range fake.Sent() {
		if request.URL != responseURL {
			continue
		}
		if contentType := request.Header.Get("Content-Type"); contentType != "" {
			t.Errorf("answer sent as %q; the presigned URL is signed without a content type", contentType)
		}
		var answer map[string]string
		check(json.Unmarshal(request.Body, &answer))
		answers = append(answers, answer)
	}

	return answers
}

func TestTheConsoleLinkPrefillsTheStack(t *testing.T) {
	client := onboardingClient(t)
	user, workspace := tests.Member(client, models.Owner)

	response := client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/create").AssertProp("stack.region", "eu-west-1")
	regions := response.Prop[[]string]("stack.regions")
	if len(regions) == 0 {
		t.Fatalf("regions = %v", regions)
	}
	link := response.Prop[string]("stack.launch_url")
	externalID := response.Prop[string]("external_id")

	console, review, _ := strings.Cut(link, "#/stacks/create/review?")
	if console != "https://us-east-1.console.aws.amazon.com/cloudformation/home?region=us-east-1" {
		t.Errorf("console = %s", console)
	}
	params := must(url.ParseQuery(review))
	want := map[string]string{
		"templateURL":           "https://sesame-templates.s3.us-east-1.amazonaws.com/" + iam.TemplateName(),
		"stackName":             "Sesame-" + workspace.Slug + "-" + externalID[len(externalID)-6:],
		"param_SesamePrincipal": "arn:aws:iam::123456789012:role/sesame",
		"param_ExternalId":      externalID,
		"param_CallbackTopic":   "arn:aws:sns:us-east-1:123456789012:sesame-onboarding",
	}
	for name, value := range want {
		if got := params.Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
}

func TestACreatedStackConnectsTheWorkspace(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	http := httpclienttest.New(client)
	user, workspace, externalID := launch(client)

	if connection := connectionOf(client, &workspace); !connection.AwaitingStack() {
		t.Fatalf("connection isn't waiting for the stack: %s", connection.Status)
	}
	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("connection.status", "pending").
		AssertProp("stack.link_expired", false)

	postStack(client, stackRequest("Create", externalID))
	finish(client, started)

	connection := connectionOf(client, &workspace)
	if connection.Status != models.ConnectionReady || *connection.RoleARN != stackRole || *connection.StackID != stackID {
		t.Errorf("connection = %s with role %v and stack %v", connection.Status, connection.RoleARN, connection.StackID)
	}
	if connection.TemplateVersion == nil || *connection.TemplateVersion != iam.TemplateVersion {
		t.Errorf("template version = %v", connection.TemplateVersion)
	}

	answers := answers(t, http)
	if len(answers) != 1 {
		t.Fatalf("answers = %v", answers)
	}
	answer := answers[0]
	if answer["Status"] != "SUCCESS" || answer["PhysicalResourceId"] != stackRole || answer["RequestId"] != "request-Create" || answer["StackId"] != stackID {
		t.Errorf("answer = %v", answer)
	}
}

func TestARepeatedDeliveryIsAnsweredAgainWithoutReconnecting(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	http := httpclienttest.New(client)
	_, workspace, externalID := launch(client)
	request := stackRequest("Create", externalID)

	postStack(client, request)
	finish(client, started)
	first := connectionOf(client, &workspace)
	postStack(client, request)

	started.AssertStartedTimes[workflows.ConnectAws](1)
	if second := connectionOf(client, &workspace); second.CredentialVersion != first.CredentialVersion || second.Status != models.ConnectionReady {
		t.Errorf("connection = %s, version %d (was %d)", second.Status, second.CredentialVersion, first.CredentialVersion)
	}
	for _, answer := range answers(t, http) {
		if answer["Status"] != "SUCCESS" {
			t.Errorf("answer = %v", answer)
		}
	}
}

func TestAnUnknownExternalIDFailsTheStack(t *testing.T) {
	client := onboardingClient(t)
	http := httpclienttest.New(client)
	launch(client)

	postStack(client, stackRequest("Create", "sesame-someoneelse"))

	answers := answers(t, http)
	if len(answers) != 1 || answers[0]["Status"] != "FAILED" || answers[0]["Reason"] != "This link has expired. Start again from Sesame." {
		t.Errorf("answers = %v", answers)
	}
}

func TestARoleSesameCannotAssumeFailsTheStack(t *testing.T) {
	client := onboardingClient(t)
	queued := queuetest.New(client)
	http := httpclienttest.New(client)
	_, workspace, externalID := launch(client)
	tests.FakeAWS(client).Deny("sts:GetCallerIdentity")

	postStack(client, stackRequest("Create", externalID))
	pushed := queued.Pushed[onboarding.RetryCallback]()
	if len(pushed) != 1 {
		t.Fatalf("pushed retries = %d; want 1", len(pushed))
	}
	client.Travel(2*time.Minute + time.Second)
	queuetest.Attempt(t, client.Context(), pushed[0].Job).AssertSucceeded()

	answers := answers(t, http)
	if len(answers) != 1 || answers[0]["Status"] != "FAILED" || !strings.HasPrefix(answers[0]["Reason"], "Sesame couldn't assume the role") {
		t.Errorf("answers = %v", answers)
	}
	if connection := connectionOf(client, &workspace); connection.Status != models.ConnectionFailed {
		t.Errorf("status = %s", connection.Status)
	}
}

func TestDeletingTheStackFailsTheConnection(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	http := httpclienttest.New(client)
	user, workspace, externalID := launch(client)
	postStack(client, stackRequest("Create", externalID))
	finish(client, started)

	postStack(client, stackRequest("Delete", externalID))

	if connection := connectionOf(client, &workspace); connection.Status != models.ConnectionFailed {
		t.Errorf("status = %s", connection.Status)
	}
	if answers := answers(t, http); answers[len(answers)-1]["Status"] != "SUCCESS" {
		t.Errorf("answers = %v", answers)
	}
	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("problem.detail", "The Sesame role was deleted in AWS.")
}

func TestAnswersOnlyGoToAWS(t *testing.T) {
	client := onboardingClient(t)
	http := httpclienttest.New(client)
	_, _, externalID := launch(client)

	for _, url := range []string{
		"https://evil.example.com/amazonaws.com",
		"https://evil.example.com#.amazonaws.com",
		"https://evil.example.com@s3.amazonaws.com",
	} {
		request := stackRequest("Create", externalID)
		request["ResponseURL"] = url
		postStack(client, request)
	}

	http.AssertNothingSent()
}

func TestAnExpiredLinkGetsAFreshExternalID(t *testing.T) {
	client := onboardingClient(t)
	http := httpclienttest.New(client)
	user, workspace, oldID := launch(client)
	client.Travel(25 * time.Hour)
	as := client.ActingAs(&user)

	freshID := as.Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("stack.link_expired", true).
		Prop[string]("external_id")
	if freshID == oldID {
		t.Fatal("the expired link kept its external ID")
	}
	as.PostJSON("/w/"+workspace.Slug+"/aws-connections/stacks", map[string]string{"region": "us-east-1"}).
		AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")
	postStack(client, stackRequest("Create", oldID))

	if answers := answers(t, http); answers[0]["Status"] != "FAILED" {
		t.Errorf("answers = %v", answers)
	}
	if connection := connectionOf(client, &workspace); connection.ExternalID.Value != freshID {
		t.Errorf("external ID = %s, want %s", connection.ExternalID.Value, freshID)
	}
}

func TestTheStackGoesInTheRegionPeopleSendFrom(t *testing.T) {
	client := onboardingClient(t)
	user, workspace, _ := launch(client)

	if region := must(model.Find[models.Workspace](client.Context(), workspace.ID)).HomeRegion; region != "us-east-1" {
		t.Errorf("home region = %s, want us-east-1", region)
	}
	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections/stacks", map[string]string{"region": "mars-1"}).
		AssertInvalid("region")
}

func TestStartingOverMakesANewLinkAndTurnsTheOldStackAway(t *testing.T) {
	client := onboardingClient(t)
	http := httpclienttest.New(client)
	user, workspace, oldID := launch(client)
	as := client.ActingAs(&user)

	as.Delete("/w/" + workspace.Slug + "/aws-connections/stacks").AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")
	if freshID := as.Get("/w/"+workspace.Slug+"/aws-connections/create").AssertProp("connection", nil).Prop[string]("external_id"); freshID == oldID {
		t.Fatal("starting over kept the external ID")
	}

	postStack(client, stackRequest("Create", oldID))
	if answers := answers(t, http); answers[0]["Status"] != "FAILED" {
		t.Errorf("answers = %v", answers)
	}
}

func TestAnOlderTemplateOffersToUpdatePermissions(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	httpclienttest.New(client)
	user, workspace, externalID := launch(client)
	postStack(client, stackRequest("Create", externalID))
	finish(client, started)
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/settings/aws").AssertProp("update_permissions_url", nil)

	connection := connectionOf(client, &workspace)
	check(model.Update(client.Context(), &connection, db.Values{"template_version": 0}))
	link := as.Get("/w/" + workspace.Slug + "/settings/aws").Prop[string]("update_permissions_url")
	if !strings.HasPrefix(link, "https://us-east-1.console.aws.amazon.com/cloudformation/home?region=us-east-1#/stacks/update/template?stackId=") {
		t.Errorf("update_permissions_url = %s", link)
	}
}

func TestSelfHostedWithoutATemplateBucketOffersTheDownload(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/aws-connections/create").
		AssertProp("stack", nil).
		AssertProp("methods.assume_role", true)
	as.PostJSON("/w/"+workspace.Slug+"/aws-connections/stacks", map[string]string{"region": "eu-west-1"}).AssertNotFound()
}

func TestPublishingUploadsTheTemplateAndOpensTheTopic(t *testing.T) {
	client := onboardingClient(t, laraveltest.FakeDisk("aws_templates"))

	client.Command("aws:publish-template").AssertSuccessful()

	client.Disk("aws_templates").AssertContents(iam.TemplateName(), iam.CloudFormationTemplate("aws", "", "", "", false))
	aws := tests.FakeAWS(client)
	if aws.CallsTo("sns:SetTopicAttributes") != 1 || aws.CallsTo("sns:Subscribe") != 1 {
		t.Errorf("topic calls = %d, subscriptions = %d", aws.CallsTo("sns:SetTopicAttributes"), aws.CallsTo("sns:Subscribe"))
	}
}

func TestPublishingNeedsATemplateBucket(t *testing.T) {
	tests.New(t).Command("aws:publish-template").AssertExitCode(1)
}

func TestTheTemplateIsPublishedOnItsOwnWithoutTouchingTheTopic(t *testing.T) {
	client := onboardingClient(t, laraveltest.FakeDisk("aws_templates"))

	check(onboarding.PublishTemplate(client.Context()))

	client.Disk("aws_templates").AssertContents(iam.TemplateName(), iam.CloudFormationTemplate("aws", "", "", "", false))
	if calls := tests.FakeAWS(client).CallsTo("sns:Subscribe"); calls != 0 {
		t.Errorf("sns:Subscribe calls = %d; want none", calls)
	}
}

func TestPublishingOnItsOwnIsSkippedWithoutATemplateBucket(t *testing.T) {
	client := tests.New(t)

	check(onboarding.PublishTemplate(client.Context()))
}

func TestTheRoleARNCanStillBePasted(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/aws-connections", map[string]any{
		"method":   "assume_role",
		"role_arn": stackRole,
	}).AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")
	finish(client, started)

	if connection := connectionOf(client, &workspace); connection.CredentialMode != models.AssumeRole || connection.Status != models.ConnectionReady {
		t.Errorf("connection = %s, %s", connection.CredentialMode, connection.Status)
	}
}

func TestSettingsAskForReceivingPermissionsOnceAnInboxNeedsThem(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	httpclienttest.New(client)
	user, workspace, externalID := launch(client)
	postStack(client, stackRequest("Create", externalID))
	finish(client, started)
	connection := connectionOf(client, &workspace)
	check(model.Update(client.Context(), &connection, db.Values{"template_version": 2}))
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/settings").AssertProp("receiving_update", nil)

	region := must(workspace.Regions().First(client.Context()))
	subDomain := tests.Identity(client, &region, models.DomainIdentity, "in.acme.io")
	check(model.Update(client.Context(), &subDomain, db.Values{"receiving": true}))
	page := as.Get("/w/"+workspace.Slug+"/settings").AssertProp("receiving_update.domain", "in.acme.io")
	if url := page.Prop[string]("receiving_update.url"); !strings.Contains(url, "/stacks/update/template?") {
		t.Errorf("url = %s", url)
	}
}

func TestARoleAWSHasNotPropagatedYetIsTriedAgain(t *testing.T) {
	client := onboardingClient(t)
	queued := queuetest.New(client)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	http := httpclienttest.New(client)
	_, workspace, externalID := launch(client)
	tests.FakeAWS(client).FailNext("sts:GetCallerIdentity", 1)

	postStack(client, stackRequest("Create", externalID))
	if got := answers(t, http); len(got) != 0 {
		t.Fatalf("answered before the role could be tried again: %v", got)
	}
	pushed := queued.Pushed[onboarding.RetryCallback]()
	if len(pushed) != 1 {
		t.Fatalf("pushed retries = %d; want 1", len(pushed))
	}

	client.Travel(20 * time.Second)
	queuetest.Attempt(t, client.Context(), pushed[0].Job).AssertSucceeded()
	finish(client, started)

	got := answers(t, http)
	if len(got) != 1 || got[0]["Status"] != "SUCCESS" {
		t.Fatalf("answers = %v", got)
	}
	if connection := connectionOf(client, &workspace); connection.Status != models.ConnectionReady {
		t.Errorf("connection = %s", connection.Status)
	}
}

func TestARoleThatNeverWorksFailsTheStackAfterTwoMinutes(t *testing.T) {
	client := onboardingClient(t)
	queued := queuetest.New(client)
	workflowtest.New(client)
	tests.FastControlPlane(client)
	http := httpclienttest.New(client)
	_, _, externalID := launch(client)
	tests.FakeAWS(client).FailNext("sts:GetCallerIdentity", 100)

	postStack(client, stackRequest("Create", externalID))
	pushed := queued.Pushed[onboarding.RetryCallback]()
	if len(pushed) != 1 {
		t.Fatalf("pushed retries = %d; want 1", len(pushed))
	}
	client.Travel(2*time.Minute + time.Second)
	queuetest.Attempt(t, client.Context(), pushed[0].Job).AssertSucceeded()

	got := answers(t, http)
	if len(got) != 1 || got[0]["Status"] != "FAILED" {
		t.Fatalf("answers = %v", got)
	}
}

func TestEachInstallationListensOnItsOwnOnboardingTopic(t *testing.T) {
	client := onboardingClient(t, laraveltest.Env(map[string]string{"AWS_ONBOARDING_TOPIC": "sesame-onboarding-dev"}))
	user, workspace := tests.Member(client, models.Owner)

	response := client.ActingAs(&user).Get("/w/" + workspace.Slug + "/aws-connections/create")
	link := response.Prop[string]("stack.launch_url")
	_, review, _ := strings.Cut(link, "#/stacks/create/review?")
	if got := must(url.ParseQuery(review)).Get("param_CallbackTopic"); got != "arn:aws:sns:us-east-1:123456789012:sesame-onboarding-dev" {
		t.Errorf("callback topic = %q", got)
	}

	other := tests.FakeAWS(client).Deliver("us-east-1", services.DefaultOnboardingTopic, stackRequest("Create", "unknown"))
	client.PostJSON("/webhooks/aws/onboarding", other).AssertForbidden()
}

func TestUpdatingPermissionsFindsTheDNSProviderOfDomainsStillWaiting(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	httpclienttest.New(client)
	_, workspace, externalID := launch(client)
	postStack(client, stackRequest("Create", externalID))
	finish(client, started)

	connection := connectionOf(client, &workspace)
	check(model.Update(client.Context(), &connection, db.Values{"template_version": iam.DnsSetupSince - 1}))
	region := tests.SendingRegion(client, &workspace, "eu-west-1")
	waiting := tests.Identity(client, &region, models.DomainIdentity, "cloudflare-acme.io")
	tests.FakeAWS(client).Deny("ses:CreateDnsSetupUrl")
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: waiting.ID}).AssertWaitingFor(workflows.CheckNow(waiting.ID))
	if provider := identityNow(client, waiting).DnsProvider; provider != nil {
		t.Fatalf("provider found while denied: %v", *provider)
	}

	tests.FakeAWS(client).Allow("ses:CreateDnsSetupUrl")
	postStack(client, stackRequest("Update", externalID))

	if provider := identityNow(client, waiting).DnsProvider; provider == nil || *provider != "Cloudflare" {
		t.Errorf("provider = %v; want Cloudflare", provider)
	}
}

func TestOutdatedPermissionsNeedTheOwnerOnTheOverviewAndInTheDomainDrawer(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	httpclienttest.New(client)
	owner, workspace, externalID := launch(client)
	postStack(client, stackRequest("Create", externalID))
	finish(client, started)
	member := tests.MemberOf(client, &workspace, models.Member)
	connection := connectionOf(client, &workspace)
	region := must(connection.Regions().First(client.Context()))
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerifying)
	overview := "/w/" + workspace.Slug + "/overview"
	drawer := identityPath(&workspace, &domain)

	client.ActingAs(&owner).Get(overview).AssertProp("permissions_outdated", false).AssertProp("update_permissions_url", nil)

	check(model.Update(client.Context(), &connection, db.Values{"template_version": iam.DnsSetupSince - 1}))
	link := client.ActingAs(&owner).Get(overview).
		AssertProp("permissions_outdated", true).
		AssertProp("needs", nil).
		Prop[string]("update_permissions_url")
	if !strings.Contains(link, "#/stacks/update/template?") {
		t.Errorf("update_permissions_url = %s", link)
	}
	client.ActingAs(&owner).Get(drawer).
		AssertProp("selected.permissions_outdated", true).
		AssertProp("selected.update_permissions_url", link).
		AssertDeferred("needs").
		LoadDeferredProps().
		AssertProp("needs.permissions_outdated", true).
		AssertProp("needs.update_permissions_url", link)

	client.ActingAs(&member).Get(overview).AssertProp("permissions_outdated", true).AssertProp("update_permissions_url", nil)
	client.ActingAs(&member).Get(drawer).AssertProp("selected.update_permissions_url", nil)
}
