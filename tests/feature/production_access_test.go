package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/models"
	"app/services/aws"
	"app/tests"
	"app/workflows"
)

// sandboxMember is a member whose workspace has us-east-1 in the sandbox.
func sandboxMember(client *laraveltest.Client, role models.Role) (models.User, models.Workspace, models.ConnectionRegion) {
	ctx := client.Context()
	user, workspace := tests.Member(client, role)
	workspaceRegion := tests.SendingRegion(client, &workspace, "us-east-1")
	region := must(model.Find[models.ConnectionRegion](ctx, workspaceRegion.ConnectionRegionID))
	check(model.Update(ctx, &region, db.Values{"status": models.RegionSandbox}))

	return user, workspace, region
}

func accessRequest(websiteURL string) map[string]any {
	return map[string]any{
		"region":             "us-east-1",
		"mail_type":          "transactional",
		"website_url":        websiteURL,
		"use_case":           "Receipts and password resets for customers who signed up on acme.io, about 2,000 a day.",
		"contacts":           []string{"ops@acme.io"},
		"follows_aws_policy": true,
		"handles_bounces":    true,
	}
}

// requested is a region under review and the run that asked for it.
func requested(client *laraveltest.Client, websiteURL string) (models.ConnectionRegion, workflows.RequestProductionAccess) {
	ctx := client.Context()
	tests.FastControlPlane(client)
	_, _, region := sandboxMember(client, models.Owner)
	check(model.Update(ctx, &region, db.Values{"status": models.RegionReview}))
	connection := must(model.Find[models.AwsConnection](ctx, region.AwsConnectionID))

	return region, workflows.RequestProductionAccess{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
		Request:            &aws.ProductionAccessRequest{MailType: aws.Transactional, WebsiteURL: websiteURL, UseCase: "Receipts"},
	}
}

func reload(client *laraveltest.Client, region models.ConnectionRegion) models.ConnectionRegion {
	return must(model.Find[models.ConnectionRegion](client.Context(), region.ID))
}

func TestDevelopersRequestProductionAccess(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, region := sandboxMember(client, models.Developer)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).
		AssertRedirect("/w/" + workspace.Slug + "/regions")

	region = reload(client, region)
	if region.Status != models.RegionReview || *region.PaMailType != aws.Transactional || *region.PaReviewStatus != aws.ReviewPending || region.PaRequestedAt == nil {
		t.Errorf("region = %s, %v, %v, %v", region.Status, region.PaMailType, region.PaReviewStatus, region.PaRequestedAt)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "production_access.requested", "workspace_id": workspace.ID})
	started.AssertStarted(func(w workflows.RequestProductionAccess) bool {
		return w.ConnectionRegionID == region.ID && w.Request != nil && len(w.Request.Contacts) == 1 && w.Request.Contacts[0] == "ops@acme.io"
	})
}

func TestViewersCannotRequestProductionAccess(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sandboxMember(client, models.Viewer)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).AssertForbidden()
}

func TestMembersSeeEachRegionAndWhatTheyMayDo(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sandboxMember(client, models.Viewer)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/regions").
		AssertOK().
		AssertInertia("regions/Index").
		AssertProp("can_request", false).
		AssertProp("can_manage", false).
		AssertProp("regions.0.region", "us-east-1").
		AssertProp("regions.0.status", "sandbox")
}

func TestTenantWorkspacesHaveNoRegionsPage(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.TenantMember(client, models.Owner)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/regions").AssertNotFound()
}

func TestARequestNeedsARealUseCaseAndBothAcknowledgements(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sandboxMember(client, models.Owner)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/production-access-requests", map[string]any{
		"region":             "us-east-1",
		"mail_type":          "transactional",
		"website_url":        "acme",
		"use_case":           "Emails.",
		"contacts":           []string{"not an email"},
		"follows_aws_policy": false,
		"handles_bounces":    false,
	}).AssertInvalid("website_url", "use_case", "contacts.0", "follows_aws_policy", "handles_bounces")
}

func TestOnlySandboxRegionsCanBeRequested(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sandboxMember(client, models.Owner)
	check(model.Update(client.Context(), &region, db.Values{"status": models.RegionProduction}))
	as := client.ActingAs(&user)

	as.PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).AssertInvalid("region")

	unknown := accessRequest("https://acme.io")
	unknown["region"] = "ap-south-1"
	as.PostJSON("/w/"+workspace.Slug+"/production-access-requests", unknown).AssertInvalid("region")
}

func TestTheRegionMovesToProductionOnceAWSGrantsAccess(t *testing.T) {
	client := tests.New(t)
	region, request := requested(client, "https://acme.io")

	run := workflowtest.Start(client, request).AssertSleeping()
	if calls := tests.FakeAWS(client).CallsTo("ses:PutAccountDetails"); calls != 1 {
		t.Errorf("PutAccountDetails calls = %d; want 1", calls)
	}

	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()

	region = reload(client, region)
	if region.Status != models.RegionProduction || *region.PaReviewStatus != aws.ReviewGranted || region.PaCaseID == nil || region.Max24h != 50_000 {
		t.Errorf("region = %s, %v, case %v, %v / day", region.Status, *region.PaReviewStatus, region.PaCaseID, region.Max24h)
	}
}

func TestADeniedRequestReturnsTheRegionToTheSandbox(t *testing.T) {
	client := tests.New(t)
	region, request := requested(client, "https://fail.example")

	run := workflowtest.Start(client, request)
	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()

	region = reload(client, region)
	if region.Status != models.RegionSandbox || *region.PaReviewStatus != aws.ReviewDenied || region.Max24h != 200 {
		t.Errorf("region = %s, %v, %v / day", region.Status, *region.PaReviewStatus, region.Max24h)
	}
}

func TestARequestAWSRefusesReturnsTheRegionToTheSandbox(t *testing.T) {
	client := tests.New(t)
	region, request := requested(client, "https://acme.io")
	tests.FakeAWS(client).Deny("ses:PutAccountDetails")

	workflowtest.Start(client, request).AssertFailed()

	region = reload(client, region)
	if region.Status != models.RegionSandbox || *region.PaReviewStatus != aws.ReviewFailed {
		t.Errorf("region = %s, %v", region.Status, *region.PaReviewStatus)
	}
}

func TestADeniedRegionCanBeRequestedAgain(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, region := sandboxMember(client, models.Owner)
	check(model.Update(client.Context(), &region, db.Values{"pa_review_status": aws.ReviewDenied}))

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).
		AssertRedirect("/w/" + workspace.Slug + "/regions")

	region = reload(client, region)
	if region.Status != models.RegionReview || *region.PaReviewStatus != aws.ReviewPending {
		t.Errorf("region = %s, %v", region.Status, *region.PaReviewStatus)
	}
	started.AssertStarted(func(w workflows.RequestProductionAccess) bool { return w.ConnectionRegionID == region.ID })
}

func TestNewCredentialsLeaveAnOpenReviewAlone(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	region, request := requested(client, "https://acme.io")
	run := workflowtest.Start(client, request)
	connection := must(model.Find[models.AwsConnection](ctx, region.AwsConnectionID))
	check(model.Update(ctx, &connection, db.Values{"credential_version": connection.CredentialVersion + 1}))

	client.Travel(61 * time.Second)
	run.Advance().AssertFailed()

	if region = reload(client, region); region.Status != models.RegionReview {
		t.Errorf("region = %s; want review", region.Status)
	}
}

func TestConnectingWatchesAReviewThatIsAlreadyOpen(t *testing.T) {
	client := tests.New(t)
	region, request := requested(client, "https://acme.io")
	workflowtest.Start(client, request).AssertSleeping()
	started := workflowtest.New(client)
	connection := must(model.Find[models.AwsConnection](client.Context(), region.AwsConnectionID))

	workflowtest.Start(client, workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           []string{"us-east-1"},
	}).AssertCompleted()

	if region = reload(client, region); region.Status != models.RegionReview {
		t.Errorf("region = %s; want review", region.Status)
	}
	started.AssertStarted(func(w workflows.RequestProductionAccess) bool {
		return w.ConnectionRegionID == region.ID && w.Request == nil
	})
}
