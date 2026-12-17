package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

func sendInvitation(client *laraveltest.Client) {
	invitee := client.Create(factories.User, func(user *models.User) { user.Email = "luca@example.com" })
	check(mail.To(&invitee).Send(client.Context(), mails.Invitation{Workspace: "Acme", Inviter: "Ada", URL: "https://sesame.example.com/i"}))
}

func TestSesameMailGoesThroughThePlatformWorkspace(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "sesame"}))
	workspace := platformWorkspace(client)
	tests.VerifiedDomain(client, &workspace, "acme.io")

	sendInvitation(client)

	message := must(model.Related[models.Message](&workspace, "messages").First(client.Context()))
	if message.Source != models.FromSystem || message.FromAddress != "sesame@acme.io" || message.RecipientsPreview != "luca@example.com" {
		t.Errorf("message = %s %s %s", message.Source, message.FromAddress, message.RecipientsPreview)
	}
}

func TestSesameMailSendsFromTheConfiguredAddress(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "sesame", "MAIL_FROM_ADDRESS": "hello@acme.io"}))
	workspace := platformWorkspace(client)
	tests.VerifiedDomain(client, &workspace, "acme.io")

	sendInvitation(client)

	client.AssertDatabaseHas("messages", db.Values{"workspace_id": workspace.ID, "from_address": "hello@acme.io"})
}

func TestSesameMailWaitsForAVerifiedDomain(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "sesame"}))
	platformWorkspace(client)

	sendInvitation(client)

	client.AssertDatabaseEmpty("messages")
}
