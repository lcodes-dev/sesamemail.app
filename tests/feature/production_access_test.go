package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"
	"go.laravel.com/workflowtest"

	"app/aws"
	"app/dns"
	"app/models"
	"app/notifications"
	"app/ses/sending"
	"app/tests"
	"app/workflows"
)

// sandboxMember is a member whose workspace has us-east-1 in the sandbox.
func sandboxMember(client *laraveltest.Client, role models.Role) (models.User, models.Workspace, models.ConnectionRegion) {
	user, workspace := tests.Member(client, role)
	region := tests.SendingRegion(client, &workspace, "us-east-1")
	check(model.Update(client.Context(), &region, db.Values{"status": models.RegionSandbox}))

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
	_, region, request := requestedBy(client, websiteURL)

	return region, request
}

// requestedBy is requested, with the owner who asked.
func requestedBy(client *laraveltest.Client, websiteURL string) (models.User, models.ConnectionRegion, workflows.RequestProductionAccess) {
	ctx := client.Context()
	tests.FastControlPlane(client)
	user, _, region := sandboxMember(client, models.Owner)
	check(model.Update(ctx, &region, db.Values{
		"status": models.RegionReview, "pa_requested_by": user.ID, "pa_requested_at": date.Now(ctx), "pa_contact": "ops@acme.io",
	}))
	connection := must(model.Find[models.AwsConnection](ctx, region.AwsConnectionID))

	return user, region, workflows.RequestProductionAccess{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
		Request:            &aws.ProductionAccessRequest{MailType: aws.Transactional, WebsiteURL: websiteURL, UseCase: "Receipts"},
	}
}

func reload(client *laraveltest.Client, region models.ConnectionRegion) models.ConnectionRegion {
	return must(model.Find[models.ConnectionRegion](client.Context(), region.ID))
}

func TestOwnersRequestProductionAccess(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, region := sandboxMember(client, models.Owner)

	client.ActingAs(&user).From("/w/"+workspace.Slug+"/settings/aws").
		PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).
		AssertRedirectBack()

	region = reload(client, region)
	if region.Status != models.RegionReview || *region.PaMailType != aws.Transactional || *region.PaReviewStatus != aws.ReviewPending || region.PaRequestedAt == nil {
		t.Errorf("region = %s, %v, %v, %v", region.Status, region.PaMailType, region.PaReviewStatus, region.PaRequestedAt)
	}
	if region.PaRequestedBy == nil || *region.PaRequestedBy != user.ID || region.PaContact == nil || *region.PaContact != "ops@acme.io" {
		t.Errorf("requested by %v, contact %v", region.PaRequestedBy, region.PaContact)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "production_access.requested", "workspace_id": workspace.ID})
	started.AssertStarted(func(w workflows.RequestProductionAccess) bool {
		return w.ConnectionRegionID == region.ID && w.Request != nil && len(w.Request.Contacts) == 1 && w.Request.Contacts[0] == "ops@acme.io"
	})
}

func TestMembersCannotRequestProductionAccess(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sandboxMember(client, models.Member)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).AssertForbidden()
}

func TestSettingsListsEachRegionAndDraftsTheRequest(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sandboxMember(client, models.Owner)

	as := client.ActingAs(&user)
	as.Get("/w/"+workspace.Slug+"/settings").
		AssertOK().
		AssertInertia("settings/Show").
		AssertProp("can_manage_aws", true).
		AssertProp("regions.0.region", "us-east-1").
		AssertProp("regions.0.status", "sandbox")
	as.Get("/w/"+workspace.Slug+"/settings/aws").
		AssertInertia("settings/Aws").
		AssertProp("draft.mail_type", "transactional").
		AssertProp("draft.contact", user.Email).
		AssertProp("draft.sends.0", "Receipts").
		AssertProp("draft.per_day", 100).
		AssertPropMissing("readiness")
}

func TestPreparingARequestChecksWhatReviewersLookFor(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sandboxMember(client, models.Owner)
	ctx := client.Context()
	domain := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	check(model.Update(ctx, &domain, db.Values{"status": models.IdentityVerified, "dkim_status": aws.DkimSuccess}))
	tests.FakeAWS(client).Publish(dns.TXT, "_dmarc.acme.io", dns.StarterDmarc)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/settings/aws?readiness=us-east-1").
		ReloadOnly("readiness").
		AssertProp("readiness.0.key", "domain").
		AssertProp("readiness.0.ready", true).
		AssertProp("readiness.0.detail", "acme.io").
		AssertProp("readiness.1.ready", true).
		AssertProp("readiness.2.key", "dmarc").
		AssertProp("readiness.2.ready", true).
		AssertProp("readiness.3.key", "mail_from").
		AssertProp("readiness.3.ready", false).
		AssertProp("readiness.3.recommended", true).
		AssertProp("readiness.4.key", "website").
		AssertProp("readiness.4.ready", true).
		AssertProp("readiness.5.key", "events").
		AssertProp("readiness.5.ready", false).
		AssertProp("readiness.7.detail", "0 sent, no bounces")
}

func TestAPlaceholderWebsiteIsAnOpenItem(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sandboxMember(client, models.Owner)
	domain := tests.Identity(client, &region, models.DomainIdentity, "soon.example")
	check(model.Update(client.Context(), &domain, db.Values{"status": models.IdentityVerified}))

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/settings/aws?readiness=us-east-1").
		ReloadOnly("readiness").
		AssertProp("readiness.2.ready", false).
		AssertProp("readiness.2.record", "_dmarc.soon.example").
		AssertProp("readiness.4.ready", false).
		AssertProp("readiness.4.problem", "placeholder")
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

	workflowtest.Start(client, request).AssertCompleted()
	if calls := tests.FakeAWS(client).CallsTo("ses:PutAccountDetails"); calls != 1 {
		t.Errorf("PutAccountDetails calls = %d; want 1", calls)
	}
	check(sending.RefreshQuotas(client.Context()))
	if region = reload(client, region); region.Status != models.RegionReview {
		t.Errorf("region = %s while AWS reviews; want review", region.Status)
	}

	client.Travel(61 * time.Second)
	check(sending.RefreshQuotas(client.Context()))

	region = reload(client, region)
	if region.Status != models.RegionProduction || *region.PaReviewStatus != aws.ReviewGranted || region.PaCaseID == nil || region.Max24h != 50_000 {
		t.Errorf("region = %s, %v, case %v, %v / day", region.Status, *region.PaReviewStatus, region.PaCaseID, region.Max24h)
	}
}

func TestADeniedRequestReturnsTheRegionToTheSandbox(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	user, region, request := requestedBy(client, "https://fail.example")

	workflowtest.Start(client, request).AssertCompleted()
	client.Travel(61 * time.Second)
	check(sending.RefreshQuotas(client.Context()))

	region = reload(client, region)
	if region.Status != models.RegionSandbox || *region.PaReviewStatus != aws.ReviewDenied || region.Max24h != 200 {
		t.Errorf("region = %s, %v, %v / day", region.Status, *region.PaReviewStatus, region.Max24h)
	}
	sent.AssertSentTo(&user, func(declined notificationtest.Sent[notifications.ProductionAccessDeclined]) bool {
		return declined.Notification.Mail.Region == "us-east-1" && declined.Notification.Mail.CaseID == *region.PaCaseID
	})

	check(sending.RefreshQuotas(client.Context()))
	sent.AssertSentTimes[notifications.ProductionAccessDeclined](1)
}

func TestAWSRefusingANewRequestAfterADeclineMarksTheCaseClosed(t *testing.T) {
	client := tests.New(t)
	region, request := requested(client, "https://fail.example")
	workflowtest.Start(client, request).AssertCompleted()
	client.Travel(61 * time.Second)
	check(sending.RefreshQuotas(client.Context()))
	check(model.Update(client.Context(), &region, db.Values{"status": models.RegionReview}))
	client.Travel(time.Minute)

	workflowtest.Start(client, request).AssertCompleted()

	region = reload(client, region)
	if region.Status != models.RegionSandbox || *region.PaReviewStatus != aws.ReviewClosed {
		t.Errorf("region = %s, %v; want sandbox, closed", region.Status, *region.PaReviewStatus)
	}
}

func TestTheRequesterHearsWhenAWSGrantsAccess(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	user, region, request := requestedBy(client, "https://acme.io")
	workflowtest.Start(client, request).AssertCompleted()

	client.Travel(61 * time.Second)
	check(sending.RefreshQuotas(client.Context()))

	sent.AssertSentTo(&user, func(granted notificationtest.Sent[notifications.ProductionAccessGranted]) bool {
		return granted.Notification.Mail.Region == region.Region && granted.Notification.Mail.Max24h == "50,000"
	})
}

func TestTheRequesterHearsWhenAWSHasntAnsweredInThreeDays(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	user, region, _ := requestedBy(client, "https://acme.io")
	check(model.Update(client.Context(), &region, db.Values{"pa_case_id": "17345529001"}))

	client.Travel(71 * time.Hour)
	check(sending.RefreshQuotas(client.Context()))
	sent.AssertNothingSent()

	client.Travel(2 * time.Hour)
	check(sending.RefreshQuotas(client.Context()))
	check(sending.RefreshQuotas(client.Context()))

	sent.AssertSentTimes[notifications.ProductionAccessWaiting](1)
	sent.AssertSentTo(&user, func(waiting notificationtest.Sent[notifications.ProductionAccessWaiting]) bool {
		return waiting.Notification.Mail.Contact == "ops@acme.io" &&
			waiting.Notification.Mail.URL == aws.SupportCaseURL("17345529001")
	})
	if region = reload(client, region); region.Status != models.RegionReview || region.PaRemindedAt == nil {
		t.Errorf("region = %s, reminded %v", region.Status, region.PaRemindedAt)
	}
}

func TestTheRequesterHearsWhenAPendingReviewHasntBeenAnsweredInThreeDays(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	user, region, request := requestedBy(client, "https://acme.io")
	workflowtest.Start(client, request).AssertCompleted()
	check(model.Update(client.Context(), &region, db.Values{"pa_requested_at": date.Now(client.Context()).Add(-73 * time.Hour)}))

	check(sending.RefreshQuotas(client.Context()))

	sent.AssertSentTimes[notifications.ProductionAccessWaiting](1)
	sent.AssertSentTo(&user, func(waiting notificationtest.Sent[notifications.ProductionAccessWaiting]) bool {
		return waiting.Notification.Mail.Contact == "ops@acme.io"
	})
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

	client.ActingAs(&user).From("/w/"+workspace.Slug+"/settings/aws").
		PostJSON("/w/"+workspace.Slug+"/production-access-requests", accessRequest("https://acme.io")).
		AssertRedirectBack()

	region = reload(client, region)
	if region.Status != models.RegionReview || *region.PaReviewStatus != aws.ReviewPending {
		t.Errorf("region = %s, %v", region.Status, *region.PaReviewStatus)
	}
	started.AssertStarted(func(w workflows.RequestProductionAccess) bool { return w.ConnectionRegionID == region.ID })
}

func TestTheQuotaRefreshSkipsFailedConnections(t *testing.T) {
	client := tests.New(t)
	region, request := requested(client, "https://acme.io")
	workflowtest.Start(client, request).AssertCompleted()
	connection := must(model.Find[models.AwsConnection](client.Context(), region.AwsConnectionID))
	check(model.Update(client.Context(), &connection, db.Values{"status": models.ConnectionFailed}))

	client.Travel(61 * time.Second)
	check(sending.RefreshQuotas(client.Context()))

	if region = reload(client, region); region.Status != models.RegionReview {
		t.Errorf("region = %s; want review left alone", region.Status)
	}
}
