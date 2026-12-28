package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"
	"go.laravel.com/workflowtest"
	"uuid"

	"app/actions"
	"app/aws"
	"app/campaigns"
	"app/jobs"
	"app/models"
	"app/onboarding"
	"app/ses/inbound"
	"app/tests"
	"app/workflows"
)

// deliverEvents pushes every pending fake SES event notification to its region's HTTPS webhook endpoint.
func deliverEvents(client *laraveltest.Client) {
	regions := must(model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		WhereEq("wiring_status", models.WiringReady).
		WhereNotNull("topic_arn").
		Get(client.Context()))
	fake := tests.FakeAWS(client)
	for _, region := range regions {
		for _, msg := range fake.PopNotifications(region.Region, "sesame-events") {
			client.PostJSON("/webhooks/ses/events/"+region.ID.String(), msg).AssertOK()
		}
	}
}

// deliverInbound releases any held inbound mail and pushes every pending fake inbound notification to its
// region's HTTPS webhook endpoint. A 5xx response leaves the notification pending, as SNS retries failed deliveries.
func deliverInbound(client *laraveltest.Client) {
	check(inbound.ReleaseHeld(client.Context()))
	regions := must(model.Query[models.ConnectionRegion]().
		Scope(models.ActiveRegions).
		WhereEq("receiving_status", models.WiringReady).
		WhereNotNull("inbound_topic_arn").
		Get(client.Context()))
	fake := tests.FakeAWS(client)
	for _, region := range regions {
		for _, msg := range fake.PopNotifications(region.Region, "sesame-inbound") {
			resp := client.PostJSON("/webhooks/ses/inbound/"+region.ID.String(), msg)
			if resp.Status >= 500 {
				fake.RequeueNotification(region.Region, "sesame-inbound", msg)
			} else {
				resp.AssertOK()
			}
		}
	}
}

// deliverOnboarding pushes every pending fake CloudFormation callback notification to the onboarding webhook.
func deliverOnboarding(client *laraveltest.Client) {
	setup := must(onboarding.OfServer(client.Context()))
	if setup == nil {
		return
	}
	fake := tests.FakeAWS(client)
	for _, msg := range fake.PopNotifications(setup.Region, setup.Topic) {
		client.PostJSON("/webhooks/aws/onboarding", msg).AssertOK()
	}
}

func TestSNSWebhooksConfirmSubscriptionsAndRejectUnauthorizedPosts(t *testing.T) {
	client := tests.New(t)
	_, region := ingestible(client)
	fake := tests.FakeAWS(client)

	subscribeURL := "https://sns.eu-west-1.amazonaws.com/?Action=ConfirmSubscription&Token=abc"
	confirm := aws.SNSMessage{
		Type:         "SubscriptionConfirmation",
		MessageID:    "confirm-1",
		TopicARN:     *region.TopicARN,
		SubscribeURL: subscribeURL,
		Signature:    "fake-signature",
	}

	client.PostJSON("/webhooks/ses/events/"+region.ID.String(), confirm).AssertOK()
	if urls := fake.ConfirmedURLs(); len(urls) != 1 || urls[0] != subscribeURL {
		t.Errorf("confirmed = %v; want [%s]", urls, subscribeURL)
	}

	invalidSig := confirm
	invalidSig.Signature = "invalid"
	client.PostJSON("/webhooks/ses/events/"+region.ID.String(), invalidSig).AssertUnauthorized()

	wrongTopic := confirm
	wrongTopic.TopicARN = "arn:aws:sns:eu-west-1:999999999999:other"
	client.PostJSON("/webhooks/ses/events/"+region.ID.String(), wrongTopic).AssertForbidden()
}

func TestScheduledCampaignDispatchesDelayedLaunchJob(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	sender := tests.VerifiedDomain(client, &workspace, "acme.io")
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(client.Context(), &list))
	template := models.Template{WorkspaceID: workspace.ID, Name: "Spring", Slug: "spring", Kind: models.TemplateMarketing}
	check(model.Create(client.Context(), &template))
	version := must(actions.SaveVersion(client.Context(), &template, actions.Draft{
		Subject: "Spring", HTML: `<p>Hi</p><a href="{{ unsubscribe_url }}">Leave</a>`,
	}, actions.Author{}))
	check(actions.Approve(client.Context(), &template, &version, &owner))

	at := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	campaign := models.Campaign{
		WorkspaceID:       workspace.ID,
		Name:              "Launch later",
		ListID:            &list.ID,
		TemplateVersionID: &version.ID,
		FromAddress:       "news@" + sender.Name,
		Status:            models.CampaignDraft,
		ScheduledAt:       &at,
	}
	check(model.Create(client.Context(), &campaign))

	check(actions.LaunchCampaign(client.Context(), &campaign, &sender))

	queued.AssertPushed(func(job queuetest.Job[actions.LaunchScheduledCampaign]) bool {
		return job.Job.CampaignID == campaign.ID
	})

	// Running early does nothing.
	queuetest.Attempt(t, client.Context(), actions.LaunchScheduledCampaign{CampaignID: campaign.ID}).AssertSucceeded()
	if updated := must(model.Find[models.Campaign](client.Context(), campaign.ID)); updated.Status != models.CampaignScheduled {
		t.Errorf("status before scheduled_at = %s; want scheduled", updated.Status)
	}

	// Running once due starts the campaign (completes immediately since list is empty).
	client.Travel(3 * time.Hour)
	queuetest.Attempt(t, client.Context(), actions.LaunchScheduledCampaign{CampaignID: campaign.ID}).AssertSucceeded()
	if updated := must(model.Find[models.Campaign](client.Context(), campaign.ID)); updated.Status != models.CampaignCompleted {
		t.Errorf("status after scheduled_at = %s; want completed", updated.Status)
	}
}

func TestFeedCampaignJobFeedsAndRequeuesWhileSending(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	sender := tests.VerifiedDomain(client, &workspace, "acme.io")
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(client.Context(), &list))
	for i := range 3 {
		join(client, &list, fmt.Sprintf("reader%d@example.com", i))
	}
	template := models.Template{WorkspaceID: workspace.ID, Name: "Issue", Slug: "issue", Kind: models.TemplateMarketing}
	check(model.Create(client.Context(), &template))
	version := must(actions.SaveVersion(client.Context(), &template, actions.Draft{
		Subject: "Issue 1", HTML: `<p>Hi</p><a href="{{ unsubscribe_url }}">Leave</a>`,
	}, actions.Author{}))
	check(actions.Approve(client.Context(), &template, &version, &owner))

	campaign := models.Campaign{
		WorkspaceID:       workspace.ID,
		Name:              "Issue 1",
		ListID:            &list.ID,
		TemplateVersionID: &version.ID,
		FromAddress:       "news@" + sender.Name,
		Status:            models.CampaignDraft,
	}
	check(model.Create(client.Context(), &campaign))
	check(actions.StartCampaign(client.Context(), &campaign, &sender))

	if got := len(queued.Pushed[campaigns.FeedCampaign]()); got != 1 {
		t.Fatalf("pushed FeedCampaign = %d; want 1", got)
	}

	queuetest.Attempt(t, client.Context(), campaigns.FeedCampaign{CampaignID: campaign.ID}).AssertSucceeded()
	if updated := must(model.Find[models.Campaign](client.Context(), campaign.ID)); updated.Status != models.CampaignSending {
		t.Errorf("status = %s; want sending", updated.Status)
	}
	if got := len(queued.Pushed[campaigns.FeedCampaign]()); got != 2 {
		t.Errorf("pushed FeedCampaign after tick = %d; want 2 (self-chained)", got)
	}
}

func TestImportContactsChunksLargeFilesAcrossJobs(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	queued := queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "Big"}
	check(model.Create(client.Context(), &list))

	var csv strings.Builder
	csv.WriteString("email,name\n")
	for i := range 2600 {
		fmt.Fprintf(&csv, "user%d@example.com,User %d\n", i, i)
	}

	imp := models.ContactImport{
		WorkspaceID: workspace.ID,
		ListID:      list.ID,
		Filename:    "big.csv",
		Status:      models.ImportQueued,
		Attested:    true,
	}
	check(model.Create(client.Context(), &imp))
	check(storage.Put(client.Context(), imp.Path(), []byte(csv.String())))

	// First slice processes 2500 rows and dispatches the continuation slice at offset 2500.
	queuetest.Attempt(t, client.Context(), jobs.ImportContacts{ImportID: imp.ID}).AssertSucceeded()

	queued.AssertPushed(func(job queuetest.Job[jobs.ImportContacts]) bool {
		return job.Job.ImportID == imp.ID && job.Job.Offset == 2500
	})
	mid := must(model.Find[models.ContactImport](client.Context(), imp.ID))
	if mid.Status != models.ImportRunning || mid.Imported != 2500 {
		t.Fatalf("after first slice = %s, imported %d; want running, 2500", mid.Status, mid.Imported)
	}

	// Second slice finishes the remaining 100 rows and marks the import done.
	queuetest.Attempt(t, client.Context(), jobs.ImportContacts{ImportID: imp.ID, Offset: 2500}).AssertSucceeded()

	done := must(model.Find[models.ContactImport](client.Context(), imp.ID))
	if done.Status != models.ImportDone || done.Imported != 2600 || done.Total != 2600 {
		t.Errorf("after final slice = %s, imported %d/%d; want done, 2600/2600", done.Status, done.Imported, done.Total)
	}
	client.AssertDatabaseCount("contacts", 2600)
	client.AssertDatabaseHas("contact_imports", db.Values{"id": imp.ID, "status": models.ImportDone})
}

func TestOwnersCanDisconnectAwsAccountAndUnsubscribeWebhooks(t *testing.T) {
	client := tests.New(t)
	owner, workspace, region := sendingMember(client, models.Owner)
	member := tests.MemberOf(client, &workspace, models.Member)
	otherOwner, otherWorkspace := tests.Member(client, models.Owner)
	otherRegion := tests.SendingRegion(client, &otherWorkspace, "us-east-1")
	subARN := "arn:aws:sns:eu-west-1:123456789012:sesame-events:sub-123"
	check(model.Update(client.Context(), &region, db.Values{"subscription_arn": subARN}))

	path := "/w/" + workspace.Slug + "/aws-connections/" + region.AwsConnectionID.String()
	client.ActingAs(&member).Delete(path).AssertForbidden()
	client.ActingAs(&otherOwner).Delete("/w/" + otherWorkspace.Slug + "/aws-connections/" + region.AwsConnectionID.String()).AssertNotFound()

	client.ActingAs(&owner).Delete(path).AssertRedirect("/w/" + workspace.Slug + "/aws-connections/create")

	if got := tests.FakeAWS(client).UnsubscribedARNs(); len(got) != 1 || got[0] != subARN {
		t.Errorf("unsubscribed ARNs = %v; want [%s]", got, subARN)
	}
	client.AssertDatabaseMissing("aws_connections", db.Values{"id": region.AwsConnectionID})
	client.AssertDatabaseHas("aws_connections", db.Values{"id": otherRegion.AwsConnectionID})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "aws_connection.disconnected", "workspace_id": workspace.ID})
}

func TestOnlyRegionsTheAppKnowsUnsubscribe(t *testing.T) {
	client := tests.New(t)
	_, region := ingestible(client)
	check(model.Update(client.Context(), &region, db.Values{"archived_at": client.Now()}))
	msg := aws.SNSMessage{
		Type:           "Notification",
		MessageID:      "stale-1",
		TopicARN:       *region.TopicARN,
		Message:        `{"eventType":"Delivery"}`,
		Signature:      "fake-signature",
		UnsubscribeURL: "https://sns.eu-west-1.amazonaws.com/?Action=Unsubscribe&SubscriptionArn=old",
	}

	client.PostJSON("/webhooks/ses/events/"+uuid.NewV7().String(), msg).AssertOK()
	if got := tests.FakeAWS(client).UnsubscribedURLs(); len(got) != 0 {
		t.Errorf("an unknown region unsubscribed %v", got)
	}
	client.PostJSON("/webhooks/ses/events/"+region.ID.String(), msg).AssertOK()
	if got := tests.FakeAWS(client).UnsubscribedURLs(); len(got) != 1 || got[0] != msg.UnsubscribeURL {
		t.Errorf("unsubscribed URLs = %v; want [%s]", got, msg.UnsubscribeURL)
	}
}

func TestALostSubscriptionComesBack(t *testing.T) {
	client := tests.New(t)
	_, broken := ingestible(client)
	_, region := ingestible(client)
	ctx := client.Context()
	keep := func() string {
		check(actions.KeepSubscriptions(ctx))
		client.Refresh(&region)

		return *region.SubscriptionARN
	}
	first := keep()
	if again := keep(); again != first {
		t.Errorf("a subscription that was there changed from %s to %s", first, again)
	}
	check(tests.FakeAWS(client).Unsubscribe(ctx, region.Target(), first))
	// One account that can't be reached doesn't keep the others from being looked at.
	check(model.Update(ctx, &broken, db.Values{"region": "eu-north-1"}))
	tests.FakeAWS(client).DenyIn("eu-north-1", "sns:Subscribe")
	if again := keep(); again == first {
		t.Error("the lost subscription didn't come back")
	}
}

func TestARegionStillBeingWiredKeepsItsSubscription(t *testing.T) {
	client := tests.New(t)
	_, region := ingestible(client)
	check(model.Update(client.Context(), &region, db.Values{"wiring_status": models.WiringPending}))
	msg := aws.SNSMessage{
		Type:           "Notification",
		MessageID:      "early-1",
		TopicARN:       *region.TopicARN,
		Message:        `{"eventType":"Delivery"}`,
		Signature:      "fake-signature",
		UnsubscribeURL: "https://sns.eu-west-1.amazonaws.com/?Action=Unsubscribe&SubscriptionArn=new",
	}

	// Another workspace's event on the shared topic, before this region's wiring has finished.
	client.PostJSON("/webhooks/ses/events/"+region.ID.String(), msg).AssertOK()

	if got := tests.FakeAWS(client).UnsubscribedURLs(); len(got) != 0 {
		t.Errorf("unsubscribed URLs = %v; want none", got)
	}
}

func TestLapsedWorkspacesUnsubscribeAfterGraceAndResubscribeOnRenewal(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SAAS_ENABLED": "true",
		"BILLING":      "creem",
	}))
	started := workflowtest.New(client)
	_, workspace, region := sendingMember(client, models.Owner)
	subARN := "arn:aws:sns:eu-west-1:123456789012:sesame-events:sub-lapsed"
	check(model.Update(client.Context(), &region, db.Values{
		"subscription_arn": subARN,
		"receiving_status": models.WiringReady,
	}))
	receiving := tests.Identity(client, &region, models.DomainIdentity, "in.acme.io")
	check(model.Update(client.Context(), &receiving, db.Values{"receiving": true, "status": models.IdentityVerified}))

	// Expired 10 days ago: still within 30-day grace period, untouched.
	recent := time.Now().UTC().Add(-10 * 24 * time.Hour)
	check(model.Update(client.Context(), &workspace, db.Values{"trial_ends_at": recent}))
	check(actions.UnsubscribeLapsedWorkspaces(client.Context()))
	if updated := must(model.Find[models.ConnectionRegion](client.Context(), region.ID)); updated.WiringStatus != models.WiringReady {
		t.Fatalf("within grace: wiring_status = %s; want ready", updated.WiringStatus)
	}

	// Expired 35 days ago: past grace period, unsubscribed.
	old := time.Now().UTC().Add(-35 * 24 * time.Hour)
	check(model.Update(client.Context(), &workspace, db.Values{"trial_ends_at": old}))
	check(actions.UnsubscribeLapsedWorkspaces(client.Context()))

	updated := must(model.Find[models.ConnectionRegion](client.Context(), region.ID))
	if updated.WiringStatus != models.WiringPending || updated.SubscriptionARN != nil {
		t.Fatalf("after grace: status = %s, sub = %v; want pending, nil", updated.WiringStatus, updated.SubscriptionARN)
	}
	if updated.ReceivingStatus == nil || *updated.ReceivingStatus != models.WiringPending {
		t.Fatalf("after grace: receiving_status = %v; want pending", updated.ReceivingStatus)
	}
	if got := tests.FakeAWS(client).UnsubscribedARNs(); len(got) != 1 || got[0] != subARN {
		t.Errorf("unsubscribed ARNs = %v; want [%s]", got, subARN)
	}

	// Once the workspace subscribes again, ResubscribeActiveWorkspaces starts WireRegion and EnableReceiving.
	future := time.Now().UTC().Add(30 * 24 * time.Hour)
	sub := models.BillingSubscription{
		WorkspaceID:      workspace.ID,
		Plan:             models.PlanSendInbox,
		Interval:         models.Monthly,
		Status:           models.SubscriptionActive,
		ProductID:        "prod_send_inbox_monthly",
		CurrentPeriodEnd: &future,
	}
	check(model.Create(client.Context(), &sub))
	check(actions.ResubscribeActiveWorkspaces(client.Context()))

	started.AssertStarted(func(w workflows.WireRegion) bool { return w.ConnectionRegionID == region.ID })
	started.AssertStarted(func(w workflows.EnableReceiving) bool { return w.IdentityID == receiving.ID })
}
