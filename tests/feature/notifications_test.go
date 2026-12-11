package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/audience"
	"app/models"
	"app/notifications"
	"app/ses/sending"
	"app/tests"
)

func TestTheGuardrailPauseTellsOwnersAndAdminsOnce(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	owner, workspace := tests.Member(client, models.Owner)
	admin := tests.MemberOf(client, &workspace, models.Admin)
	developer := tests.MemberOf(client, &workspace, models.Developer)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	week(client, &workspace, 1000, 78, 0)

	check(sending.PauseUnhealthy(client.Context()))
	check(sending.PauseUnhealthy(client.Context()))

	for _, user := range []*models.User{&owner, &admin} {
		sent.AssertSentTo(user, func(paused notificationtest.Sent[notifications.SendingPaused]) bool {
			return paused.Queued && paused.Notification.Workspace == workspace.Name
		})
	}
	sent.AssertNotSentTo[notifications.SendingPaused](&developer)
	sent.AssertSentTimes[notifications.SendingPaused](2)
}

func TestACampaignSesamePausesTellsItsOwners(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	s := setupCampaign(client)
	campaign := s.sending(client)
	check(model.Update(client.Context(), &s.workspace, db.Values{"sending_status": models.Paused}))

	check(audience.Feed(client.Context()))

	sent.AssertSentTo(&s.owner, func(paused notificationtest.Sent[notifications.CampaignPaused]) bool {
		return paused.Notification.Campaign == campaign.Name && paused.Notification.Reason != ""
	})
}
