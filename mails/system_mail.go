package mails

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/services/aws"
)

// SystemMail sends invitations and password resets through SES, from SYSTEM_MAIL_FROM.
type SystemMail struct{}

func (SystemMail) Send(ctx context.Context, email *mail.Email) error {
	from := strings.ToLower(email.From.Email)
	sender, err := systemSender(ctx, from)
	if db.IsNotFound(err) {
		return fmt.Errorf("%s isn't verified on the AWS connection that sends system mail", from)
	}
	if err != nil {
		return err
	}

	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	outgoing := aws.OutgoingEmail{
		From:    email.From.String(),
		To:      addresses(email.To),
		Cc:      addresses(email.CC),
		Bcc:     addresses(email.BCC),
		ReplyTo: addresses(email.ReplyTo),
		Subject: email.Subject,
	}
	if email.HTML != "" {
		outgoing.HTML = &email.HTML
	}
	if email.Text != "" {
		outgoing.Text = &email.Text
	}

	if outcome := driver.SendEmail(ctx, sender.Target(), outgoing); outcome.Kind != aws.Accepted {
		return fmt.Errorf("SES didn't accept system mail: %+v", outcome)
	}

	return nil
}

// systemSender finds the identity on the platform's own AWS connection. Without SaaS, the first connection is
// the admin's.
func systemSender(ctx context.Context, from string) (models.Identity, error) {
	connections := model.Query[models.AwsConnection]().OrderBy("created_at")
	if services.From(ctx).Sesame.SaasEnabled {
		connections = connections.WhereNull("workspace_id")
	}

	connection, err := connections.First(ctx)
	if err != nil {
		return models.Identity{}, err
	}

	return model.Query[models.Identity]().
		WhereEq("aws_connection_id", connection.ID).
		Scope(models.SendsAs(from)).
		First(ctx)
}

func addresses(list []mail.Address) []string {
	formatted := make([]string, len(list))
	for i, address := range list {
		formatted[i] = address.String()
	}

	return formatted
}
