package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/campaigns"
	"app/models"
	"app/notifications"
	"app/ses/sending"
	"app/tests"
)

func TestTheGuardrailPauseTellsOwnersOnce(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	secondOwner := tests.MemberOf(client, &workspace, models.Owner)
	member := tests.MemberOf(client, &workspace, models.Member)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	week(client, &workspace, 1000, 78, 0)

	check(sending.PauseUnhealthy(client.Context()))
	check(sending.PauseUnhealthy(client.Context()))

	for _, user := range []*models.User{&owner, &secondOwner} {
		sent.AssertSentTo(user, func(paused notificationtest.Sent[notifications.SendingPaused]) bool {
			return paused.Queued && paused.Notification.Workspace == workspace.Name
		})
	}
	sent.AssertNotSentTo[notifications.SendingPaused](&member)
	sent.AssertSentTimes[notifications.SendingPaused](2)
}

func TestACampaignSesamePausesTellsItsOwners(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(model.Update(client.Context(), &s.workspace, db.Values{"sending_status": models.Paused}))

	check(campaigns.Feed(client.Context()))

	sent.AssertSentTo(&s.owner, func(paused notificationtest.Sent[notifications.CampaignPaused]) bool {
		return paused.Notification.Campaign == campaign.Name && paused.Notification.Reason != ""
	})
}

func TestAConnectionSesameCanNoLongerReadTellsItsManagersOnce(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	owner := tests.MemberOf(client, &workspace, models.Owner)
	fake := tests.FakeAWS(client)
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", ""))
	fake.DenyIn("eu-west-1", "s3:GetObject")

	deliverInbound(client)
	deliverInbound(client)

	sent.AssertSentTo(&owner, func(attention notificationtest.Sent[notifications.ConnectionNeedsAttention]) bool {
		return attention.Notification.Problem != ""
	})
	// The workspace's two owners hear once each, though reading S3 was denied on both deliveries.
	sent.AssertSentTimes[notifications.ConnectionNeedsAttention](2)
}
