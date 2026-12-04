package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/mails"
	"app/models"
	"app/tests"
)

func withSystemMail(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{"SYSTEM_MAIL_FROM": "noreply@acme.io"}))
}

func TestSystemMailGoesThroughSESFromAVerifiedSender(t *testing.T) {
	client := withSystemMail(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	region := tests.SendingRegion(client, &workspace, "eu-west-1")
	domain := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	check(model.Update(ctx, &domain, db.Values{"status": models.IdentityVerified}))

	check(mail.To(user).Send(ctx, mails.ResetPassword{Name: user.Name, URL: "https://sesame.test/reset"}))

	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 1 {
		t.Errorf("SendEmail calls = %d; want 1", calls)
	}
}

func TestSystemMailFailsWithoutAVerifiedSender(t *testing.T) {
	client := withSystemMail(t)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")

	if err := mail.To(user).Send(client.Context(), mails.ResetPassword{Name: user.Name, URL: "https://sesame.test/reset"}); err == nil {
		t.Error("send succeeded; want an error")
	}
	if calls := tests.FakeAWS(client).CallsTo("ses:SendEmail"); calls != 0 {
		t.Errorf("SendEmail calls = %d; want 0", calls)
	}
}
