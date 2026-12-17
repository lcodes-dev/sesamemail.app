package actions

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"

	"go.laravel.com/db"
	laravelmail "go.laravel.com/mail"
	"go.laravel.com/model"

	"app/models"
)

// SystemMail sends Sesame's own mail, such as invitations and password resets, through the platform workspace's
// AWS connection, so a self-hosted install needs no other mail service. MAIL_MAILER=sesame picks it.
type SystemMail struct {
	// From is MAIL_FROM_ADDRESS. Without it, mail goes from sesame@ the workspace's first verified domain.
	From string
}

func (s *SystemMail) Send(ctx context.Context, email *laravelmail.Email) error {
	workspace, err := models.PlatformWorkspace(ctx)
	if err != nil {
		return err
	}
	if workspace == nil {
		slog.WarnContext(ctx, "system mail dropped: no workspace has a platform owner yet", "subject", email.Subject)
		return nil
	}
	from, err := s.sender(ctx, workspace)
	if err != nil {
		return err
	}
	if from == "" {
		slog.WarnContext(ctx, "system mail dropped: verify a domain in the platform workspace, or set MAIL_FROM_ADDRESS to a verified sender",
			"workspace", workspace.Slug, "subject", email.Subject)
		return nil
	}

	payload := models.Payload{
		From:    (&mail.Address{Name: email.From.Name, Address: from}).String(),
		To:      addresses(email.To),
		Cc:      addresses(email.CC),
		Bcc:     addresses(email.BCC),
		ReplyTo: addresses(email.ReplyTo),
		Subject: email.Subject,
		HTML:    models.OptionalString(email.HTML),
		Text:    models.OptionalString(email.Text),
	}
	if _, _, err := Admit(ctx, workspace, SystemSend, Outgoing{Payload: payload}, email.ID); err != nil {
		if refused, ok := errors.AsType[*SendError](err); ok {
			slog.WarnContext(ctx, "system mail refused", "workspace", workspace.Slug, "subject", email.Subject, "refused", refused.Message)
			return nil
		}
		return err
	}

	return nil
}

// SystemSender is the address Sesame's own mail goes from, or "" when the platform workspace can't send any yet.
func SystemSender(ctx context.Context, from string) (string, error) {
	workspace, err := models.PlatformWorkspace(ctx)
	if err != nil || workspace == nil {
		return "", err
	}

	return (&SystemMail{From: from}).sender(ctx, workspace)
}

func (s *SystemMail) sender(ctx context.Context, workspace *models.Workspace) (string, error) {
	if s.From != "" {
		return s.From, nil
	}
	domain, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("kind", models.DomainIdentity).
		WhereEq("status", models.IdentityVerified).
		WhereEq("receiving", false).
		OrderBy("verified_at").
		First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return "sesame@" + domain.Name, nil
}

func addresses(list []laravelmail.Address) []string {
	out := make([]string, len(list))
	for i, address := range list {
		out[i] = address.Email
	}

	return out
}
